package app

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/mc/auth"
	"github.com/NoelOrin/kusa/internal/secrets"
	"github.com/NoelOrin/kusa/internal/ui"
)

func (a *App) cmdListAccounts(ctx context.Context) ([]ui.AccountView, string, error) {
	if a.auth == nil {
		return nil, "", nil
	}
	accounts, err := a.auth.Accounts(ctx)
	if err != nil {
		return nil, "", err
	}
	active := ""
	if a.auth.Meta != nil {
		if id, err := a.auth.Meta.ActiveID(ctx); err == nil {
			active = id
		}
	}
	views := make([]ui.AccountView, 0, len(accounts))
	for _, acc := range accounts {
		views = append(views, ui.AccountView{
			ID: acc.ID, Method: string(acc.Method), Username: acc.Username,
			UUID: acc.UUID, Server: acc.Server,
		})
	}
	return views, active, nil
}

// cmdLoginAccount 登录账号并设为活跃账号。
func (a *App) cmdLoginAccount(ctx context.Context, method, username, password, server string) (ui.AccountView, error) {
	if a.auth == nil {
		return ui.AccountView{}, fmt.Errorf("app: 尚未启动")
	}
	m := auth.Method(method)
	switch m {
	case auth.MethodYggdrasil:
		if strings.TrimSpace(username) == "" {
			return ui.AccountView{}, fmt.Errorf("app: 请输入 Yggdrasil 用户名")
		}
		if password == "" {
			return ui.AccountView{}, fmt.Errorf("app: 请输入 Yggdrasil 密码")
		}
	case auth.MethodMicrosoft:
		if secrets.MSClientIDValue() == "" {
			return ui.AccountView{}, fmt.Errorf("app: 当前构建未内置 Microsoft 登录 Client ID，无法使用 Microsoft 登录")
		}
	}
	req := auth.LoginRequest{Username: username, Password: password, Server: server}
	req.Prompt = func(raw string) error {
		return a.Platform.OpenURL(ctx, raw)
	}
	if m == auth.MethodMicrosoft && a.configSnapshot().Launch.EffectiveMsAuthFlow() == config.MsAuthFlowDeviceCode {
		// 设备代码流：登录进行中把 user_code 与验证地址经事件总线送到界面，
		// 同时自动打开验证网页并把代码放进剪贴板，方便直接粘贴。
		req.OnDeviceCode = func(p auth.DeviceCodePrompt) {
			if a.Bus != nil {
				a.Bus.Publish(event.TopicAccountDeviceCode, event.AccountDeviceCode{
					UserCode: p.UserCode, VerificationURL: p.VerificationURL,
				})
			}
			_ = a.Platform.OpenURL(ctx, p.VerificationURL)
			_ = a.Platform.SetText(ctx, p.UserCode)
		}
	}
	id, err := a.auth.Login(ctx, m, req)
	if err != nil {
		return ui.AccountView{}, err
	}
	if err := a.auth.SetActive(ctx, id.Account.ID); err != nil {
		return ui.AccountView{}, err
	}
	return ui.AccountView{
		ID: id.Account.ID, Method: string(id.Account.Method), Username: id.Account.Username,
		UUID: id.Account.UUID, Server: id.Account.Server,
	}, nil
}

// cmdSetActiveAccount 切换活跃账号。
func (a *App) cmdSetActiveAccount(ctx context.Context, id string) error {
	if a.auth == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	return a.auth.SetActive(ctx, id)
}

// cmdLogoutAccount 注销账号。
func (a *App) cmdLogoutAccount(ctx context.Context, id string) error {
	if a.auth == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	return a.auth.Logout(ctx, id)
}

// cmdGetAccountSkin 查询指定账号的当前皮肤信息。
func (a *App) cmdGetAccountSkin(ctx context.Context, id string) (ui.AccountSkinView, error) {
	if a.auth == nil {
		return ui.AccountSkinView{}, fmt.Errorf("app: 尚未启动")
	}
	if strings.TrimSpace(id) == "" {
		return ui.AccountSkinView{}, fmt.Errorf("app: 账号 ID 不能为空")
	}
	if acc, offline := a.offlineAccount(ctx, id); offline {
		return a.offlineSkinView(acc)
	}
	skin, err := a.auth.Skin(ctx, id)
	if err != nil {
		return ui.AccountSkinView{}, err
	}
	view := ui.AccountSkinView{
		PlayerName: skin.PlayerName, UUID: skin.UUID, TextureURL: skin.TextureURL, Model: skin.Model,
	}
	if idt, err := a.auth.Identity(ctx, id); err == nil {
		view.CapeURL = idt.Account.CapeURL
	}
	return view, nil
}

// maxSkinFileSize 是本地皮肤 PNG 的大小上限。
const maxSkinFileSize = 4 << 20

// cmdUploadAccountSkin 读取本地 PNG 并上传为指定账号的皮肤。
func (a *App) cmdUploadAccountSkin(ctx context.Context, id, path, model string) error {
	if a.auth == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("app: 账号 ID 不能为空")
	}
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("app: 皮肤文件路径不能为空")
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("app: 读取皮肤文件失败: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("app: 皮肤文件不是普通文件: %s", path)
	}
	if info.Size() > maxSkinFileSize {
		return fmt.Errorf("app: 皮肤文件过大（上限 %d MB）", maxSkinFileSize>>20)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("app: 读取皮肤文件失败: %w", err)
	}
	if _, offline := a.offlineAccount(ctx, id); offline {
		return a.saveOfflineSkin(id, data, model)
	}
	return a.auth.SetSkin(ctx, id, data, model)
}

// cmdGetInstanceMods 扫描实例 mods 目录并返回 mod 列表。
