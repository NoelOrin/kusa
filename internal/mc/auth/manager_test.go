package auth

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/platform"
)

// fakeProvider 是可注入行为的认证 Provider，用于 Manager 编排测试。
type fakeProvider struct {
	method          Method
	loginIdentity   Identity
	loginErr        error
	validateErr     error
	refreshIdentity Identity
	refreshErr      error
	logins          int
	refreshes       int
}

func (f *fakeProvider) Method() Method { return f.method }

func (f *fakeProvider) Login(_ context.Context, _ LoginRequest) (Identity, error) {
	f.logins++
	return f.loginIdentity, f.loginErr
}

func (f *fakeProvider) Refresh(_ context.Context, _ Token) (Identity, error) {
	f.refreshes++
	return f.refreshIdentity, f.refreshErr
}

func (f *fakeProvider) Validate(_ context.Context, _ Token) error {
	return f.validateErr
}

func newTestManager(t *testing.T, p Provider, dir string) (*Manager, *CredentialStore, *memoryAccountStore) {
	t.Helper()
	secrets := NewCredentialStore(dir, newFakeKeyProtector(7))
	meta := newMemoryAccountStore()
	providers := map[Method]Provider{}
	if p != nil {
		providers[p.Method()] = p
	}
	return NewManager(providers, secrets, meta), secrets, meta
}

func TestManagerLoginPersistsSecretAndMeta(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "secrets")
	account := Account{ID: "m-1", Method: MethodMicrosoft, Username: "Steve", UUID: "550e8400-e29b-41d4-a716-446655440000"}
	tok := Token{AccessToken: "secret-access", RefreshToken: "secret-refresh", Method: MethodMicrosoft, ExpiresAt: time.Now().Add(time.Hour)}
	fp := &fakeProvider{method: MethodMicrosoft, loginIdentity: Identity{Account: account, Token: tok}}
	m, secrets, meta := newTestManager(t, fp, dir)
	id, err := m.Login(context.Background(), MethodMicrosoft, LoginRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if id.Account.ID != account.ID || id.Token.AccessToken != tok.AccessToken {
		t.Fatalf("Login() = %+v", id)
	}
	if _, ok := meta.records[account.ID]; !ok {
		t.Fatal("账号元数据未写入")
	}
	loaded, err := secrets.Load(context.Background(), account.ID)
	if err != nil || loaded.AccessToken != tok.AccessToken {
		t.Fatalf("凭据未写入: %+v, %v", loaded, err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, account.ID+".enc"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "secret-access") || strings.Contains(string(raw), "secret-refresh") {
		t.Fatal("密文文件出现明文令牌")
	}
	if err := m.SetActive(context.Background(), account.ID); err != nil {
		t.Fatal(err)
	}
	active, err := m.Active(context.Background())
	if err != nil || active.Account.ID != account.ID {
		t.Fatalf("Active() = %+v, %v", active, err)
	}
}

func TestManagerLoginRejectsUnavailableSecretStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "secrets")
	fp := &fakeProvider{method: MethodMicrosoft, loginIdentity: Identity{Account: Account{ID: "m-1", Method: MethodMicrosoft}}}
	secrets := NewCredentialStore(dir, unsupportedProtector{})
	meta := newMemoryAccountStore()
	m := NewManager(map[Method]Provider{MethodMicrosoft: fp}, secrets, meta)
	_, err := m.Login(context.Background(), MethodMicrosoft, LoginRequest{})
	if !errors.Is(err, ErrSecretStore) || !errors.Is(err, platform.ErrUnsupported) {
		t.Fatalf("Login() = %v, want ErrSecretStore + platform.ErrUnsupported", err)
	}
	if fp.logins != 0 {
		t.Fatal("凭据存储不可用时不应发起登录")
	}
	if len(meta.records) != 0 {
		t.Fatal("失败时不得写入账号元数据")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("失败时不得产生文件: %v", entries)
	}
}

func TestManagerLoginRollsBackSecretWhenMetaFails(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "secrets")
	account := Account{ID: "m-1", Method: MethodMicrosoft, Username: "Steve"}
	fp := &fakeProvider{method: MethodMicrosoft, loginIdentity: Identity{Account: account, Token: Token{AccessToken: "tok", Method: MethodMicrosoft}}}
	m, secrets, meta := newTestManager(t, fp, dir)
	meta.fail = errors.New("meta down")
	if _, err := m.Login(context.Background(), MethodMicrosoft, LoginRequest{}); err == nil {
		t.Fatal("元数据写入失败应返回错误")
	}
	if _, err := secrets.Load(context.Background(), account.ID); err == nil {
		t.Fatal("元数据失败后应回滚已写凭据")
	}
	if _, err := os.Stat(filepath.Join(dir, account.ID+".enc")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("回滚后凭据文件仍存在: %v", err)
	}
}

func TestManagerIdentityRefreshesAndWritesBack(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "secrets")
	account := Account{ID: "m-1", Method: MethodMicrosoft, Username: "Steve", UUID: "550e8400-e29b-41d4-a716-446655440000", LastLogin: time.Now().Add(-time.Hour)}
	oldTok := Token{AccessToken: "old-access", RefreshToken: "old-refresh", Method: MethodMicrosoft, ExpiresAt: time.Now().Add(-time.Hour)}
	newTok := Token{AccessToken: "new-access", RefreshToken: "new-refresh", Method: MethodMicrosoft, ExpiresAt: time.Now().Add(time.Hour)}
	fp := &fakeProvider{
		method:          MethodMicrosoft,
		loginIdentity:   Identity{Account: account, Token: oldTok},
		validateErr:     fmt.Errorf("auth: 令牌过期: %w", ErrTokenExpired),
		refreshIdentity: Identity{Account: account, Token: newTok},
	}
	m, secrets, _ := newTestManager(t, fp, dir)
	if _, err := m.Login(context.Background(), MethodMicrosoft, LoginRequest{}); err != nil {
		t.Fatal(err)
	}
	id, err := m.Identity(context.Background(), account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if id.Token.AccessToken != newTok.AccessToken || fp.refreshes != 1 {
		t.Fatalf("Identity() = %+v, refreshes=%d", id, fp.refreshes)
	}
	loaded, err := secrets.Load(context.Background(), account.ID)
	if err != nil || loaded.AccessToken != newTok.AccessToken || loaded.RefreshToken != newTok.RefreshToken {
		t.Fatalf("刷新后未回写凭据: %+v, %v", loaded, err)
	}
}

func TestManagerRefreshFailureNoOfflineFallback(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "secrets")
	account := Account{ID: "m-1", Method: MethodMicrosoft, Username: "Steve"}
	oldTok := Token{AccessToken: "old-access", RefreshToken: "old-refresh", Method: MethodMicrosoft}
	refreshBoom := errors.New("refresh 网络失败")
	fp := &fakeProvider{
		method:        MethodMicrosoft,
		loginIdentity: Identity{Account: account, Token: oldTok},
		validateErr:   fmt.Errorf("auth: 令牌过期: %w", ErrTokenExpired),
		refreshErr:    refreshBoom,
	}
	m, secrets, _ := newTestManager(t, fp, dir)
	if _, err := m.Login(context.Background(), MethodMicrosoft, LoginRequest{}); err != nil {
		t.Fatal(err)
	}
	_, err := m.Identity(context.Background(), account.ID)
	if !errors.Is(err, ErrTokenExpired) || !errors.Is(err, refreshBoom) {
		t.Fatalf("Identity() = %v, want ErrTokenExpired wrapping 原错", err)
	}
	loaded, lerr := secrets.Load(context.Background(), account.ID)
	if lerr != nil || loaded.AccessToken != oldTok.AccessToken {
		t.Fatalf("刷新失败不得改写或删除凭据: %+v, %v", loaded, lerr)
	}
}

func TestManagerLogoutRemovesBoth(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "secrets")
	account := Account{ID: "m-1", Method: MethodMicrosoft, Username: "Steve"}
	fp := &fakeProvider{method: MethodMicrosoft, loginIdentity: Identity{Account: account, Token: Token{AccessToken: "tok", Method: MethodMicrosoft}}}
	m, secrets, meta := newTestManager(t, fp, dir)
	if _, err := m.Login(context.Background(), MethodMicrosoft, LoginRequest{}); err != nil {
		t.Fatal(err)
	}
	if err := m.Logout(context.Background(), account.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := meta.records[account.ID]; ok {
		t.Fatal("登出后账号元数据仍存在")
	}
	if _, err := secrets.Load(context.Background(), account.ID); err == nil {
		t.Fatal("登出后凭据仍存在")
	}
	if _, err := m.Identity(context.Background(), account.ID); !errors.Is(err, ErrAccountNotFound) {
		t.Fatalf("登出后 Identity() = %v, want ErrAccountNotFound", err)
	}
}
