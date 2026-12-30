package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/platform"
)

// MicrosoftEndpoints 是 Microsoft 登录链路的可注入端点集合。
type MicrosoftEndpoints struct {
	// AuthorizeURL 是 OAuth 授权页地址。
	AuthorizeURL string
	// TokenURL 是 OAuth 授权码/刷新令牌换取地址。
	TokenURL string
	// XboxLiveURL 是 Xbox Live 用户令牌交换地址。
	XboxLiveURL string
	// XSTSURL 是 XSTS 授权地址。
	XSTSURL string
	// MinecraftAuthURL 是 Minecraft 服务令牌交换地址。
	MinecraftAuthURL string
	// ProfileURL 是 Minecraft 角色资料地址。
	ProfileURL string
	// SkinURL 是 Minecraft 皮肤上传地址。
	SkinURL string
}

// defaultMicrosoftEndpoints 返回 Microsoft 官方端点。
func defaultMicrosoftEndpoints() MicrosoftEndpoints {
	return MicrosoftEndpoints{
		AuthorizeURL:     "https://login.microsoftonline.com/consumers/oauth2/v2.0/authorize",
		TokenURL:         "https://login.microsoftonline.com/consumers/oauth2/v2.0/token",
		XboxLiveURL:      "https://user.auth.xboxlive.com/user/authenticate",
		XSTSURL:          "https://xsts.auth.xboxlive.com/xsts/authorize",
		MinecraftAuthURL: "https://api.minecraftservices.com/authentication/login_with_xbox",
		ProfileURL:       "https://api.minecraftservices.com/minecraft/profile",
		SkinURL:          "https://api.minecraftservices.com/minecraft/profile/skins",
	}
}

// MicrosoftProvider 实现 Microsoft OAuth2 + PKCE 本地回环登录与 Xbox 令牌链路。
type MicrosoftProvider struct {
	// ClientID 是 Microsoft OAuth 应用 ID；为空表示登录不可用。
	ClientID string
	// RedirectURI 是本地回环回调地址；为空或非回环地址表示登录不可用。
	RedirectURI string
	// OS 提供打开系统浏览器能力；可为空（仅 Prompt 模式可用）。
	OS platform.OS
	// Endpoints 是登录链路端点，可在测试或私有环境覆盖。
	Endpoints MicrosoftEndpoints
	// Client 是 HTTP 客户端；为空时使用 http.DefaultClient。
	Client *http.Client
}

// NewMicrosoftProvider 创建 Microsoft Provider，并填入配置中的客户端参数。
func NewMicrosoftProvider(cfg config.Launcher, os platform.OS) *MicrosoftProvider {
	return &MicrosoftProvider{
		ClientID:    cfg.MicrosoftClientID,
		RedirectURI: cfg.MicrosoftRedirectURI,
		OS:          os,
		Endpoints:   defaultMicrosoftEndpoints(),
	}
}

// Method 返回 Microsoft 认证方式。
func (*MicrosoftProvider) Method() Method {
	return MethodMicrosoft
}

// httpClient 返回生效的 HTTP 客户端。
func (p *MicrosoftProvider) httpClient() *http.Client {
	if p.Client != nil {
		return p.Client
	}
	return http.DefaultClient
}

// redirectURL 校验并返回配置的回环回调地址；配置缺失或非法时返回 ErrUnsupportedMethod。
func (p *MicrosoftProvider) redirectURL() (*url.URL, error) {
	if p.ClientID == "" || p.RedirectURI == "" {
		return nil, fmt.Errorf("auth: Microsoft 登录未配置 clientID/redirectURI: %w", ErrUnsupportedMethod)
	}
	u, err := validateLoopbackURL(p.RedirectURI)
	if err != nil {
		return nil, fmt.Errorf("auth: Microsoft 登录不可用: %w: %w", ErrUnsupportedMethod, err)
	}
	return u, nil
}

// pkceFromVerifier 由 code_verifier 计算 S256 code_challenge。
func pkceFromVerifier(verifier string) (string, string) {
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

// newPKCE 生成随机 code_verifier 与 S256 code_challenge。
func newPKCE() (string, string, error) {
	buf := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", "", fmt.Errorf("auth: 生成 PKCE: %w", err)
	}
	verifier := base64.RawURLEncoding.EncodeToString(buf)
	v, c := pkceFromVerifier(verifier)
	return v, c, nil
}

// msCallbackResult 是回环回调处理器投递的结果。
type msCallbackResult struct {
	code string
	err  error
}

// Login 启动本地回环回调、引导用户完成 Microsoft 授权并完成 Xbox/Minecraft 令牌交换。
func (p *MicrosoftProvider) Login(ctx context.Context, req LoginRequest) (Identity, error) {
	if err := ctx.Err(); err != nil {
		return Identity{}, fmt.Errorf("auth: Microsoft 登录已取消: %w: %w", ErrCancelled, err)
	}
	redirect, err := p.redirectURL()
	if err != nil {
		return Identity{}, err
	}
	verifier, challenge, err := newPKCE()
	if err != nil {
		return Identity{}, err
	}
	stateBytes := make([]byte, 24)
	if _, err := io.ReadFull(rand.Reader, stateBytes); err != nil {
		return Identity{}, fmt.Errorf("auth: 生成 Microsoft state: %w", err)
	}
	state := base64.RawURLEncoding.EncodeToString(stateBytes)

	port := redirect.Port()
	if port == "" {
		port = "0"
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(redirect.Hostname(), port))
	if err != nil {
		return Identity{}, fmt.Errorf("auth: 启动 Microsoft 回环监听: %w", err)
	}
	defer listener.Close()
	_, actualPort, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		return Identity{}, fmt.Errorf("auth: 解析 Microsoft 回环监听地址: %w", err)
	}
	actual := url.URL{
		Scheme:   "http",
		Host:     net.JoinHostPort(redirect.Hostname(), actualPort),
		Path:     redirect.Path,
		RawQuery: redirect.RawQuery,
	}
	redirectURI := actual.String()

	resultCh := make(chan msCallbackResult, 1)
	srv := &http.Server{
		ReadHeaderTimeout: 10 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if redirect.Path != "" && r.URL.Path != redirect.Path {
				http.NotFound(w, r)
				return
			}
			q := r.URL.Query()
			if errCode := q.Get("error"); errCode != "" {
				select {
				case resultCh <- msCallbackResult{err: fmt.Errorf("auth: Microsoft 授权被拒绝: %s: %w", errCode, ErrCancelled)}:
				default:
				}
				http.Error(w, "Microsoft 授权失败", http.StatusBadRequest)
				return
			}
			if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(state)) != 1 {
				select {
				case resultCh <- msCallbackResult{err: fmt.Errorf("auth: Microsoft 回调 state 不匹配: %w", ErrCancelled)}:
				default:
				}
				http.Error(w, "state 不匹配", http.StatusBadRequest)
				return
			}
			code := q.Get("code")
			if code == "" {
				select {
				case resultCh <- msCallbackResult{err: fmt.Errorf("auth: Microsoft 回调缺少 code: %w", ErrCancelled)}:
				default:
				}
				http.Error(w, "缺少 code", http.StatusBadRequest)
				return
			}
			select {
			case resultCh <- msCallbackResult{code: code}:
			default:
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "<!doctype html><meta charset=\"utf-8\"><title>kusa</title><p>登录已完成，请返回 kusa。</p>")
		})}
	go func() { _ = srv.Serve(listener) }()
	defer srv.Close()

	params := url.Values{}
	params.Set("client_id", p.ClientID)
	params.Set("response_type", "code")
	params.Set("redirect_uri", redirectURI)
	params.Set("scope", "XboxLive.signin offline_access")
	params.Set("state", state)
	params.Set("code_challenge", challenge)
	params.Set("code_challenge_method", "S256")
	authURL := p.Endpoints.AuthorizeURL + "?" + params.Encode()

	var code string
	if req.Prompt != nil {
		if err := req.Prompt(authURL); err != nil {
			return Identity{}, fmt.Errorf("auth: Microsoft 登录已取消: %w: %w", ErrCancelled, err)
		}
		select {
		case res := <-resultCh:
			if res.err != nil {
				return Identity{}, res.err
			}
			code = res.code
		case <-ctx.Done():
			return Identity{}, fmt.Errorf("auth: Microsoft 登录已取消: %w: %w", ErrCancelled, ctx.Err())
		default:
			return Identity{}, fmt.Errorf("auth: Microsoft 登录已取消: %w", ErrCancelled)
		}
	} else {
		if p.OS == nil {
			return Identity{}, fmt.Errorf("auth: 打开 Microsoft 授权页: %w", platform.ErrUnsupported)
		}
		if err := p.OS.OpenURL(ctx, authURL); err != nil {
			return Identity{}, fmt.Errorf("auth: 打开 Microsoft 授权页: %w", err)
		}
		select {
		case res := <-resultCh:
			if res.err != nil {
				return Identity{}, res.err
			}
			code = res.code
		case <-ctx.Done():
			return Identity{}, fmt.Errorf("auth: Microsoft 登录已取消: %w: %w", ErrCancelled, ctx.Err())
		}
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", p.ClientID)
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("code_verifier", verifier)
	form.Set("scope", "XboxLive.signin offline_access")
	oauth, err := p.requestToken(ctx, form, ErrInvalidCredentials)
	if err != nil {
		return Identity{}, err
	}
	return p.completeLogin(ctx, oauth)
}

// msOAuthToken 是 OAuth 令牌端点响应。
type msOAuthToken struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

// requestToken 用表单请求 OAuth 令牌端点，失败时按 expiredErr 分类。
func (p *MicrosoftProvider) requestToken(ctx context.Context, form url.Values, expiredErr error) (msOAuthToken, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.Endpoints.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return msOAuthToken{}, fmt.Errorf("auth: 创建 Microsoft 令牌请求: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return msOAuthToken{}, fmt.Errorf("auth: 请求 Microsoft 令牌: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return msOAuthToken{}, fmt.Errorf("auth: 读取 Microsoft 令牌响应: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var e struct {
			Error       string `json:"error"`
			Description string `json:"error_description"`
		}
		_ = json.Unmarshal(data, &e)
		detail := e.Description
		if detail == "" {
			detail = e.Error
		}
		if detail == "" {
			detail = strings.TrimSpace(string(data))
		}
		if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return msOAuthToken{}, fmt.Errorf("auth: Microsoft OAuth 令牌请求失败（%s）: %w", detail, expiredErr)
		}
		return msOAuthToken{}, fmt.Errorf("auth: Microsoft OAuth 令牌请求失败: HTTP %d: %s", resp.StatusCode, detail)
	}
	var tok msOAuthToken
	if err := json.Unmarshal(data, &tok); err != nil {
		return msOAuthToken{}, fmt.Errorf("auth: 解析 Microsoft 令牌响应: %w", err)
	}
	if tok.AccessToken == "" {
		return msOAuthToken{}, fmt.Errorf("auth: Microsoft OAuth 响应缺少 access_token: %w", expiredErr)
	}
	return tok, nil
}

// Refresh 用 OAuth refresh_token 刷新并重跑 Xbox/XSTS/Minecraft 令牌链路。
func (p *MicrosoftProvider) Refresh(ctx context.Context, tok Token) (Identity, error) {
	if err := ctx.Err(); err != nil {
		return Identity{}, fmt.Errorf("auth: Microsoft 刷新已取消: %w", err)
	}
	if _, err := p.redirectURL(); err != nil {
		return Identity{}, err
	}
	if tok.RefreshToken == "" {
		return Identity{}, fmt.Errorf("auth: Microsoft 刷新令牌为空: %w", ErrTokenExpired)
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("client_id", p.ClientID)
	form.Set("refresh_token", tok.RefreshToken)
	form.Set("scope", "XboxLive.signin offline_access")
	oauth, err := p.requestToken(ctx, form, ErrTokenExpired)
	if err != nil {
		return Identity{}, err
	}
	if oauth.RefreshToken == "" {
		oauth.RefreshToken = tok.RefreshToken
	}
	return p.completeLogin(ctx, oauth)
}

// Validate 校验 Microsoft 令牌非空且未过期。
func (p *MicrosoftProvider) Validate(ctx context.Context, tok Token) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("auth: Microsoft 校验已取消: %w", err)
	}
	if tok.AccessToken == "" {
		return fmt.Errorf("auth: Microsoft 访问令牌为空: %w", ErrTokenExpired)
	}
	if !tok.ExpiresAt.IsZero() && !time.Now().Before(tok.ExpiresAt) {
		return fmt.Errorf("auth: Microsoft 访问令牌已过期: %w", ErrTokenExpired)
	}
	return nil
}

// doJSON 发送 JSON 请求并返回状态码与响应体。
func (p *MicrosoftProvider) doJSON(ctx context.Context, method, rawURL string, payload any, bearer string) (int, []byte, error) {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, fmt.Errorf("auth: 编码 Microsoft 请求: %w", err)
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return 0, nil, fmt.Errorf("auth: 创建 Microsoft 请求: %w", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("auth: 请求 Microsoft 服务: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, nil, fmt.Errorf("auth: 读取 Microsoft 服务响应: %w", err)
	}
	return resp.StatusCode, data, nil
}

// xboxResponse 是 Xbox Live / XSTS 响应中的令牌与声明。
type xboxResponse struct {
	Token         string `json:"Token"`
	DisplayClaims struct {
		XUI []struct {
			UHS string `json:"uhs"`
		} `json:"xui"`
	} `json:"DisplayClaims"`
}

// xboxLive 用 OAuth 访问令牌换取 Xbox Live 用户令牌与用户哈希。
func (p *MicrosoftProvider) xboxLive(ctx context.Context, oauthToken string) (string, string, error) {
	var payload struct {
		Properties struct {
			AuthMethod string `json:"AuthMethod"`
			SiteName   string `json:"SiteName"`
			RpsTicket  string `json:"RpsTicket"`
		} `json:"Properties"`
		RelyingParty string `json:"RelyingParty"`
		TokenType    string `json:"TokenType"`
	}
	payload.Properties.AuthMethod = "RPS"
	payload.Properties.SiteName = "user.auth.xboxlive.com"
	payload.Properties.RpsTicket = "d=" + oauthToken
	payload.RelyingParty = "http://auth.xboxlive.com"
	payload.TokenType = "JWT"
	status, data, err := p.doJSON(ctx, http.MethodPost, p.Endpoints.XboxLiveURL, payload, "")
	if err != nil {
		return "", "", err
	}
	if status < 200 || status >= 300 {
		return "", "", fmt.Errorf("auth: Xbox Live 认证失败: HTTP %d: %s", status, strings.TrimSpace(string(data)))
	}
	var resp xboxResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", "", fmt.Errorf("auth: 解析 Xbox Live 响应: %w", err)
	}
	if resp.Token == "" || len(resp.DisplayClaims.XUI) == 0 || resp.DisplayClaims.XUI[0].UHS == "" {
		return "", "", fmt.Errorf("auth: Xbox Live 响应缺少令牌或 uhs")
	}
	return resp.Token, resp.DisplayClaims.XUI[0].UHS, nil
}

// xsts 用 Xbox Live 令牌换取 XSTS 令牌与用户哈希。
func (p *MicrosoftProvider) xsts(ctx context.Context, xblToken string) (string, string, error) {
	var payload struct {
		Properties struct {
			SandboxID  string   `json:"SandboxId"`
			UserTokens []string `json:"UserTokens"`
		} `json:"Properties"`
		RelyingParty string `json:"RelyingParty"`
		TokenType    string `json:"TokenType"`
	}
	payload.Properties.SandboxID = "RETAIL"
	payload.Properties.UserTokens = []string{xblToken}
	payload.RelyingParty = "rp://api.minecraftservices.com/"
	payload.TokenType = "JWT"
	status, data, err := p.doJSON(ctx, http.MethodPost, p.Endpoints.XSTSURL, payload, "")
	if err != nil {
		return "", "", err
	}
	if status < 200 || status >= 300 {
		return "", "", fmt.Errorf("auth: XSTS 授权失败: HTTP %d: %s", status, strings.TrimSpace(string(data)))
	}
	var resp xboxResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", "", fmt.Errorf("auth: 解析 XSTS 响应: %w", err)
	}
	if resp.Token == "" || len(resp.DisplayClaims.XUI) == 0 || resp.DisplayClaims.XUI[0].UHS == "" {
		return "", "", fmt.Errorf("auth: XSTS 响应缺少令牌或 uhs")
	}
	return resp.Token, resp.DisplayClaims.XUI[0].UHS, nil
}

// minecraftLogin 用 XSTS 令牌换取 Minecraft 服务访问令牌。
func (p *MicrosoftProvider) minecraftLogin(ctx context.Context, uhs, xstsToken string) (string, error) {
	payload := struct {
		IdentityToken string `json:"identityToken"`
	}{IdentityToken: "XBL3.0 x=" + uhs + ";" + xstsToken}
	status, data, err := p.doJSON(ctx, http.MethodPost, p.Endpoints.MinecraftAuthURL, payload, "")
	if err != nil {
		return "", err
	}
	if status < 200 || status >= 300 {
		return "", fmt.Errorf("auth: Minecraft 登录失败: HTTP %d: %s", status, strings.TrimSpace(string(data)))
	}
	var resp struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", fmt.Errorf("auth: 解析 Minecraft 登录响应: %w", err)
	}
	if resp.AccessToken == "" {
		return "", fmt.Errorf("auth: Minecraft 登录响应缺少 access_token")
	}
	return resp.AccessToken, nil
}

// mcProfile 是 Minecraft 角色资料响应。
type mcProfile struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Skins []struct {
		URL     string `json:"url"`
		Variant string `json:"variant"`
	} `json:"skins"`
	Capes []struct {
		URL string `json:"url"`
	} `json:"capes"`
}

// fetchProfile 读取当前 Minecraft 角色资料。
func (p *MicrosoftProvider) fetchProfile(ctx context.Context, mcToken string) (mcProfile, error) {
	status, data, err := p.doJSON(ctx, http.MethodGet, p.Endpoints.ProfileURL, nil, mcToken)
	if err != nil {
		return mcProfile{}, err
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return mcProfile{}, fmt.Errorf("auth: 获取 Minecraft 角色失败: %w", ErrInvalidCredentials)
	}
	if status < 200 || status >= 300 {
		return mcProfile{}, fmt.Errorf("auth: 获取 Minecraft 角色失败: HTTP %d: %s", status, strings.TrimSpace(string(data)))
	}
	var profile mcProfile
	if err := json.Unmarshal(data, &profile); err != nil {
		return mcProfile{}, fmt.Errorf("auth: 解析 Minecraft 角色资料: %w", err)
	}
	if profile.ID == "" || profile.Name == "" {
		return mcProfile{}, fmt.Errorf("auth: Minecraft 角色资料缺少 id 或 name")
	}
	return profile, nil
}

// completeLogin 用 OAuth 令牌完成 Xbox Live → XSTS → Minecraft → 角色资料链路。
func (p *MicrosoftProvider) completeLogin(ctx context.Context, oauth msOAuthToken) (Identity, error) {
	xblToken, _, err := p.xboxLive(ctx, oauth.AccessToken)
	if err != nil {
		return Identity{}, err
	}
	xstsToken, uhs, err := p.xsts(ctx, xblToken)
	if err != nil {
		return Identity{}, err
	}
	mcToken, err := p.minecraftLogin(ctx, uhs, xstsToken)
	if err != nil {
		return Identity{}, err
	}
	profile, err := p.fetchProfile(ctx, mcToken)
	if err != nil {
		return Identity{}, err
	}
	uuid := normalizeUUID(profile.ID)
	skinURL := ""
	if len(profile.Skins) > 0 {
		skinURL = profile.Skins[0].URL
	}
	capeURL := ""
	if len(profile.Capes) > 0 {
		capeURL = profile.Capes[0].URL
	}
	now := time.Now().UTC()
	expiresAt := time.Time{}
	if oauth.ExpiresIn > 0 {
		expiresAt = now.Add(time.Duration(oauth.ExpiresIn) * time.Second)
	}
	return Identity{
		Account: Account{
			ID:        uuid,
			Method:    MethodMicrosoft,
			Username:  profile.Name,
			UUID:      uuid,
			XUID:      uhs,
			SkinURL:   skinURL,
			CapeURL:   capeURL,
			CreatedAt: now,
			LastLogin: now,
		},
		Token: Token{
			AccessToken:  mcToken,
			RefreshToken: oauth.RefreshToken,
			ExpiresAt:    expiresAt,
			Method:       MethodMicrosoft,
		},
	}, nil
}
