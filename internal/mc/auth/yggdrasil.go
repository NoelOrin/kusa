package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultYggdrasilServer 是官方 Yggdrasil 认证服务器地址。
const DefaultYggdrasilServer = "https://authserver.mojang.com"

// YggdrasilProvider 是 Yggdrasil 认证协议客户端。
type YggdrasilProvider struct {
	// Server 是认证服务器根地址，必须为 https 或本地回环 http。
	Server string
	// Client 是 HTTP 客户端；为空时使用 http.DefaultClient。
	Client *http.Client
}

// NewYggdrasilProvider 创建 Yggdrasil Provider；服务器地址在每次请求入口校验。
func NewYggdrasilProvider(server string) *YggdrasilProvider {
	return &YggdrasilProvider{Server: strings.TrimRight(server, "/")}
}

// Method 返回 Yggdrasil 认证方式。
func (*YggdrasilProvider) Method() Method {
	return MethodYggdrasil
}

// providerForServer 返回绑定指定认证服务器地址的副本，用于账号级 Server 覆盖。
func (p *YggdrasilProvider) providerForServer(server string) Provider {
	clone := *p
	clone.Server = strings.TrimRight(server, "/")
	return &clone
}

// validateYggdrasilServer 仅在外系统入口校验服务器地址：https，或 http 本地回环。
func validateYggdrasilServer(raw string) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("auth: Yggdrasil 服务器地址为空")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return "", fmt.Errorf("auth: 非法 Yggdrasil 服务器 %q", raw)
	}
	if u.Scheme == "https" {
		return strings.TrimRight(raw, "/"), nil
	}
	if u.Scheme == "http" && isLoopbackHost(u.Hostname()) {
		return strings.TrimRight(raw, "/"), nil
	}
	return "", fmt.Errorf("auth: 非法 Yggdrasil 服务器 %q：需要 https 或本地回环 http", raw)
}

// httpClient 返回生效的 HTTP 客户端。
func (p *YggdrasilProvider) httpClient() *http.Client {
	if p.Client != nil {
		return p.Client
	}
	return http.DefaultClient
}

// post 向 Yggdrasil 服务器发送 JSON POST 请求并返回状态码与响应体。
func (p *YggdrasilProvider) post(ctx context.Context, server, path string, payload any) (int, []byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, fmt.Errorf("auth: 编码 Yggdrasil 请求: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, fmt.Errorf("auth: 创建 Yggdrasil 请求: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("auth: 请求 Yggdrasil %s: %w", path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, nil, fmt.Errorf("auth: 读取 Yggdrasil 响应: %w", err)
	}
	return resp.StatusCode, data, nil
}

// yggErrorMessage 解析 Yggdrasil 错误响应中的 error/errorMessage。
func yggErrorMessage(data []byte) string {
	var e struct {
		Error        string `json:"error"`
		ErrorMessage string `json:"errorMessage"`
	}
	if json.Unmarshal(data, &e) != nil {
		return strings.TrimSpace(string(data))
	}
	if e.ErrorMessage != "" {
		return e.ErrorMessage
	}
	return e.Error
}

// yggAuthResponse 是 /authenticate 与 /refresh 的响应。
type yggAuthResponse struct {
	AccessToken     string `json:"accessToken"`
	ClientToken     string `json:"clientToken"`
	SelectedProfile *struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"selectedProfile"`
}

// yggIdentity 由响应构造身份快照。
func (p *YggdrasilProvider) yggIdentity(server string, tok Token, resp yggAuthResponse) (Identity, error) {
	if resp.AccessToken == "" || resp.SelectedProfile == nil || resp.SelectedProfile.ID == "" {
		return Identity{}, fmt.Errorf("auth: Yggdrasil 响应缺少令牌或角色: %w", ErrInvalidCredentials)
	}
	uuid := normalizeUUID(resp.SelectedProfile.ID)
	now := time.Now().UTC()
	tok.AccessToken = resp.AccessToken
	if resp.ClientToken != "" {
		tok.RefreshToken = resp.ClientToken
	}
	tok.Method = MethodYggdrasil
	return Identity{
		Account: Account{
			ID:        uuid,
			Method:    MethodYggdrasil,
			Username:  resp.SelectedProfile.Name,
			UUID:      uuid,
			Server:    server,
			CreatedAt: now,
			LastLogin: now,
		},
		Token: tok,
	}, nil
}

// Login 调用 /authserver/authenticate 登录 Yggdrasil 账号。
func (p *YggdrasilProvider) Login(ctx context.Context, req LoginRequest) (Identity, error) {
	if err := ctx.Err(); err != nil {
		return Identity{}, fmt.Errorf("auth: Yggdrasil 登录已取消: %w", err)
	}
	server := req.Server
	if server == "" {
		server = p.Server
	}
	server, err := validateYggdrasilServer(server)
	if err != nil {
		return Identity{}, err
	}
	payload := map[string]any{
		"username": req.Username,
		"password": req.Password,
		"agent":    map[string]any{"name": "minecraft", "version": 1},
	}
	status, data, err := p.post(ctx, server, "/authserver/authenticate", payload)
	if err != nil {
		return Identity{}, err
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return Identity{}, fmt.Errorf("auth: Yggdrasil 登录失败（%s）: %w", yggErrorMessage(data), ErrInvalidCredentials)
	}
	if status < 200 || status >= 300 {
		return Identity{}, fmt.Errorf("auth: Yggdrasil 认证请求失败: HTTP %d: %s", status, yggErrorMessage(data))
	}
	var resp yggAuthResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return Identity{}, fmt.Errorf("auth: 解析 Yggdrasil 认证响应: %w", err)
	}
	return p.yggIdentity(server, Token{}, resp)
}

// Refresh 调用 /authserver/refresh 换取新令牌并重新解析角色信息。
func (p *YggdrasilProvider) Refresh(ctx context.Context, tok Token) (Identity, error) {
	if err := ctx.Err(); err != nil {
		return Identity{}, fmt.Errorf("auth: Yggdrasil 刷新已取消: %w", err)
	}
	server, err := validateYggdrasilServer(p.Server)
	if err != nil {
		return Identity{}, err
	}
	payload := map[string]any{
		"accessToken": tok.AccessToken,
		"clientToken": tok.RefreshToken,
	}
	status, data, err := p.post(ctx, server, "/authserver/refresh", payload)
	if err != nil {
		return Identity{}, err
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return Identity{}, fmt.Errorf("auth: Yggdrasil 令牌已过期（%s）: %w", yggErrorMessage(data), ErrTokenExpired)
	}
	if status < 200 || status >= 300 {
		return Identity{}, fmt.Errorf("auth: Yggdrasil 刷新请求失败: HTTP %d: %s", status, yggErrorMessage(data))
	}
	var resp yggAuthResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return Identity{}, fmt.Errorf("auth: 解析 Yggdrasil 刷新响应: %w", err)
	}
	return p.yggIdentity(server, tok, resp)
}

// Validate 调用 /authserver/validate；204 有效，401/403 映射为 ErrTokenExpired。
func (p *YggdrasilProvider) Validate(ctx context.Context, tok Token) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("auth: Yggdrasil 校验已取消: %w", err)
	}
	server, err := validateYggdrasilServer(p.Server)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"accessToken": tok.AccessToken,
		"clientToken": tok.RefreshToken,
	}
	status, data, err := p.post(ctx, server, "/authserver/validate", payload)
	if err != nil {
		return err
	}
	if status >= 200 && status < 300 {
		return nil
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return fmt.Errorf("auth: Yggdrasil 令牌已过期（%s）: %w", yggErrorMessage(data), ErrTokenExpired)
	}
	return fmt.Errorf("auth: Yggdrasil 校验请求失败: HTTP %d: %s", status, yggErrorMessage(data))
}

// Invalidate 调用 /authserver/invalidate 注销服务端令牌。
func (p *YggdrasilProvider) Invalidate(ctx context.Context, tok Token) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("auth: Yggdrasil 注销已取消: %w", err)
	}
	server, err := validateYggdrasilServer(p.Server)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"accessToken": tok.AccessToken,
		"clientToken": tok.RefreshToken,
	}
	status, data, err := p.post(ctx, server, "/authserver/invalidate", payload)
	if err != nil {
		return err
	}
	if status >= 200 && status < 300 {
		return nil
	}
	return fmt.Errorf("auth: Yggdrasil 注销请求失败: HTTP %d: %s", status, yggErrorMessage(data))
}
