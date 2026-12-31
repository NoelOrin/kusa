package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/NoelOrin/kusa/internal/platform"
)

// AccountStore 是账号元数据与活跃账号的持久化接口，由 internal/store 实现。
type AccountStore interface {
	// ListAccounts 返回全部账号元数据。
	ListAccounts(ctx context.Context) ([]Account, error)
	// UpsertAccount 新增或更新账号元数据。
	UpsertAccount(ctx context.Context, a Account) error
	// DeleteAccount 删除指定账号元数据。
	DeleteAccount(ctx context.Context, id string) error
	// ActiveID 返回当前活跃账号 ID；未设置时为空串。
	ActiveID(ctx context.Context) (string, error)
	// SetActiveID 设置当前活跃账号 ID。
	SetActiveID(ctx context.Context, id string) error
}

// Manager 编排账号元数据、加密凭据与各认证 Provider。
type Manager struct {
	// Providers 按认证方式注册 Provider。
	Providers map[Method]Provider
	// Secrets 是加密凭据存储。
	Secrets *CredentialStore
	// Meta 是账号元数据与活跃账号存储。
	Meta AccountStore
}

// NewManager 创建账号管理器。
func NewManager(providers map[Method]Provider, secrets *CredentialStore, meta AccountStore) *Manager {
	return &Manager{Providers: providers, Secrets: secrets, Meta: meta}
}

// Accounts 返回全部账号元数据。
func (m *Manager) Accounts(ctx context.Context) ([]Account, error) {
	accounts, err := m.Meta.ListAccounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("auth: 读取账号列表: %w", err)
	}
	return accounts, nil
}

// account 按 ID 查找账号元数据。
func (m *Manager) account(ctx context.Context, id string) (Account, error) {
	accounts, err := m.Meta.ListAccounts(ctx)
	if err != nil {
		return Account{}, fmt.Errorf("auth: 读取账号列表: %w", err)
	}
	for _, a := range accounts {
		if a.ID == id {
			return a, nil
		}
	}
	return Account{}, fmt.Errorf("auth: 账号 %q: %w", id, ErrAccountNotFound)
}

// Login 用指定认证方式登录，先探测凭据保护可用性，再按凭据优先于元数据的顺序持久化。
func (m *Manager) Login(ctx context.Context, method Method, req LoginRequest) (Identity, error) {
	p, ok := m.Providers[method]
	if !ok || p == nil {
		return Identity{}, fmt.Errorf("auth: 登录方式 %q: %w", method, ErrUnsupportedMethod)
	}
	if m.Secrets == nil || m.Secrets.Protector == nil {
		return Identity{}, fmt.Errorf("auth: 凭据存储不可用: %w: %w", ErrSecretStore, platform.ErrUnsupported)
	}
	probe := []byte("kusa-secret-probe")
	blob, err := m.Secrets.Protector.Protect(probe)
	if err != nil {
		return Identity{}, fmt.Errorf("auth: 凭据保护不可用: %w: %w", ErrSecretStore, err)
	}
	opened, err := m.Secrets.Protector.Unprotect(blob)
	if err != nil {
		return Identity{}, fmt.Errorf("auth: 凭据保护不可用: %w: %w", ErrSecretStore, err)
	}
	if string(opened) != string(probe) {
		return Identity{}, fmt.Errorf("auth: 凭据保护往返校验失败: %w", ErrSecretStore)
	}
	id, err := p.Login(ctx, req)
	if err != nil {
		return Identity{}, err
	}
	if err := m.Secrets.Save(ctx, id.Account.ID, id.Token); err != nil {
		return Identity{}, err
	}
	if err := m.Meta.UpsertAccount(ctx, id.Account); err != nil {
		if rerr := m.Secrets.Delete(ctx, id.Account.ID); rerr != nil {
			return Identity{}, fmt.Errorf("auth: 保存账号元数据失败: %w（回滚凭据失败: %w）", err, rerr)
		}
		return Identity{}, fmt.Errorf("auth: 保存账号元数据失败: %w", err)
	}
	return id, nil
}

// Identity 返回指定账号的身份快照；令牌过期时刷新并回写密文，不降级为离线。
func (m *Manager) Identity(ctx context.Context, id string) (Identity, error) {
	account, err := m.account(ctx, id)
	if err != nil {
		return Identity{}, err
	}
	p, ok := m.Providers[account.Method]
	if !ok || p == nil {
		return Identity{}, fmt.Errorf("auth: 账号认证方式 %q: %w", account.Method, ErrUnsupportedMethod)
	}
	if sp, ok := p.(interface{ providerForServer(string) Provider }); ok && account.Server != "" {
		p = sp.providerForServer(account.Server)
	}
	tok, err := m.Secrets.Load(ctx, id)
	if err != nil {
		return Identity{}, err
	}
	if err := p.Validate(ctx, tok); err != nil {
		if !errors.Is(err, ErrTokenExpired) {
			return Identity{}, fmt.Errorf("auth: 校验账号 %q 令牌: %w", id, err)
		}
		refreshed, rerr := p.Refresh(ctx, tok)
		if rerr != nil {
			return Identity{}, fmt.Errorf("auth: 刷新账号 %q 令牌: %w: %w", id, ErrTokenExpired, rerr)
		}
		if refreshed.Account.ID == "" {
			refreshed.Account = account
		}
		if err := m.Secrets.Save(ctx, id, refreshed.Token); err != nil {
			return Identity{}, err
		}
		if err := m.Meta.UpsertAccount(ctx, refreshed.Account); err != nil {
			return Identity{}, fmt.Errorf("auth: 更新账号 %q 元数据: %w", id, err)
		}
		return refreshed, nil
	}
	return Identity{Account: account, Token: tok}, nil
}

// Active 返回当前活跃账号的身份快照。
func (m *Manager) Active(ctx context.Context) (Identity, error) {
	id, err := m.Meta.ActiveID(ctx)
	if err != nil {
		return Identity{}, fmt.Errorf("auth: 读取活跃账号: %w", err)
	}
	if id == "" {
		return Identity{}, fmt.Errorf("auth: 未设置活跃账号: %w", ErrAccountNotFound)
	}
	return m.Identity(ctx, id)
}

// SetActive 设置当前活跃账号 ID。
func (m *Manager) SetActive(ctx context.Context, id string) error {
	if err := m.Meta.SetActiveID(ctx, id); err != nil {
		return fmt.Errorf("auth: 设置活跃账号 %q: %w", id, err)
	}
	return nil
}

// Logout 尝试注销远端 Yggdrasil 令牌，删除凭据后再删除元数据。
//
// 远端注销失败不阻断本地清除，但会在本地清理完成后返回该错误供上层展示。
func (m *Manager) Logout(ctx context.Context, id string) error {
	var invalidateErr error
	if tok, err := m.Secrets.Load(ctx, id); err == nil {
		if account, aerr := m.account(ctx, id); aerr == nil {
			if p := m.Providers[account.Method]; p != nil {
				if inv, ok := p.(interface {
					Invalidate(context.Context, Token) error
				}); ok {
					invalidateErr = inv.Invalidate(ctx, tok)
				}
			}
		}
	}
	if err := m.Secrets.Delete(ctx, id); err != nil {
		return fmt.Errorf("auth: 删除账号 %q 凭据: %w", id, err)
	}
	if err := m.Meta.DeleteAccount(ctx, id); err != nil {
		return fmt.Errorf("auth: 删除账号 %q 元数据: %w", id, err)
	}
	if invalidateErr != nil {
		return fmt.Errorf("auth: 注销账号 %q 远端令牌: %w", id, invalidateErr)
	}
	return nil
}
