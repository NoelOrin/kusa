package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/platform"
)

type fakeOS struct {
	platform.OS
	mu     sync.Mutex
	opened string
}

func (f *fakeOS) OpenURL(_ context.Context, u string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = u
	return nil
}

func (f *fakeOS) openedURL() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.opened
}

func TestMicrosoftPKCEChallenge(t *testing.T) {
	// RFC 7636 Appendix B 测试向量。
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	_, challenge := pkceFromVerifier(verifier)
	if challenge != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Fatalf("challenge = %q", challenge)
	}
	v, c, err := newPKCE()
	if err != nil {
		t.Fatal(err)
	}
	if v2, c2 := pkceFromVerifier(v); len(v) < 43 || v2 != v || c2 != c || c == "" {
		t.Fatalf("随机 PKCE 非法: %q %q", v, c)
	}
	sum := sha256.Sum256([]byte(v))
	if c != base64.RawURLEncoding.EncodeToString(sum[:]) {
		t.Fatalf("challenge 不是 S256: %q", c)
	}
}

type msTestState struct {
	challenge string
	refreshed int
}

func newMicrosoftTestServer(t *testing.T, st *msTestState) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			if err := r.ParseForm(); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if r.Form.Get("client_id") != "test-client" {
				writeYggError(w, http.StatusUnauthorized, "invalid_client", "client_id 不匹配")
				return
			}
			switch r.Form.Get("grant_type") {
			case "authorization_code":
				if r.Form.Get("code") != "auth-code" || r.Form.Get("code_verifier") == "" {
					writeYggError(w, http.StatusBadRequest, "invalid_grant", "授权码或 verifier 错误")
					return
				}
				sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
				if base64.RawURLEncoding.EncodeToString(sum[:]) != st.challenge {
					writeYggError(w, http.StatusBadRequest, "invalid_grant", "PKCE 校验失败")
					return
				}
			case "refresh_token":
				if r.Form.Get("refresh_token") != "ms-refresh" {
					writeYggError(w, http.StatusBadRequest, "invalid_grant", "刷新令牌无效")
					return
				}
				st.refreshed++
			default:
				writeYggError(w, http.StatusBadRequest, "unsupported_grant_type", "未知 grant_type")
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  "ms-oauth",
				"refresh_token": "ms-refresh",
				"expires_in":    3600,
			})
		case "/xbl":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Token":         "xbl-token",
				"DisplayClaims": map[string]any{"xui": []map[string]string{{"uhs": "uhs-1"}}},
			})
		case "/xsts":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Token":         "xsts-token",
				"DisplayClaims": map[string]any{"xui": []map[string]string{{"uhs": "uhs-1"}}},
			})
		case "/mc-auth":
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "mc-access-1"})
		case "/profile":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":    "550e8400e29b41d4a716446655440000",
				"name":  "Steve",
				"skins": []map[string]string{{"url": "https://textures.example/skin.png", "variant": "slim"}},
				"capes": []map[string]string{{"url": "https://textures.example/cape.png"}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
}

func microsoftTestProvider(cfg config.Launcher, srvURL string, os platform.OS) *MicrosoftProvider {
	p := NewMicrosoftProvider(cfg, os)
	p.Endpoints = MicrosoftEndpoints{
		AuthorizeURL:     "https://login.example.com/authorize",
		TokenURL:         srvURL + "/token",
		XboxLiveURL:      srvURL + "/xbl",
		XSTSURL:          srvURL + "/xsts",
		MinecraftAuthURL: srvURL + "/mc-auth",
		ProfileURL:       srvURL + "/profile",
		SkinURL:          srvURL + "/skin",
	}
	return p
}

func loopbackPrompt(t *testing.T, st *msTestState) func(string) error {
	t.Helper()
	return func(raw string) error {
		u, err := url.Parse(raw)
		if err != nil {
			return err
		}
		q := u.Query()
		if q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("state") == "" || !strings.Contains(q.Get("scope"), "XboxLive.signin") {
			return fmt.Errorf("授权 URL 参数不完整: %s", raw)
		}
		redirect := q.Get("redirect_uri")
		if !strings.HasPrefix(redirect, "http://127.0.0.1:") && !strings.HasPrefix(redirect, "http://localhost:") {
			return fmt.Errorf("redirect_uri 非回环地址: %s", redirect)
		}
		st.challenge = q.Get("code_challenge")
		resp, err := http.Get(redirect + "?code=auth-code&state=" + url.QueryEscape(q.Get("state")))
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("回调响应 = %d", resp.StatusCode)
		}
		return nil
	}
}

func TestMicrosoftLoopbackSuccess(t *testing.T) {
	st := &msTestState{}
	srv := newMicrosoftTestServer(t, st)
	defer srv.Close()
	cfg := config.Default()
	cfg.MicrosoftClientID = "test-client"
	cfg.MicrosoftRedirectURI = "http://127.0.0.1:0"
	p := microsoftTestProvider(cfg, srv.URL, &fakeOS{})
	id, err := p.Login(context.Background(), LoginRequest{Prompt: loopbackPrompt(t, st)})
	if err != nil {
		t.Fatal(err)
	}
	if id.Account.Method != MethodMicrosoft || id.Account.Username != "Steve" || id.Account.XUID != "uhs-1" || id.Account.SkinURL != "https://textures.example/skin.png" {
		t.Fatalf("Account = %+v", id.Account)
	}
	if id.Token.AccessToken != "mc-access-1" || id.Token.RefreshToken != "ms-refresh" || id.Token.Method != MethodMicrosoft || id.Token.ExpiresAt.IsZero() {
		t.Fatalf("Token = %+v", id.Token)
	}
	_, _, _, _, userType, _, _ := id.TokenFields()
	if userType != "mojang" {
		t.Fatalf("userType = %q", userType)
	}
	// 刷新沿用 OAuth refresh_token 并重跑 Xbox/XSTS/Minecraft 链路。
	refreshed, err := p.Refresh(context.Background(), id.Token)
	if err != nil || refreshed.Token.AccessToken != "mc-access-1" || st.refreshed != 1 {
		t.Fatalf("Refresh() = %+v, %v, refreshed=%d", refreshed, err, st.refreshed)
	}
}

func TestMicrosoftCancelReturnsErrCancelled(t *testing.T) {
	st := &msTestState{}
	srv := newMicrosoftTestServer(t, st)
	defer srv.Close()
	cfg := config.Default()
	cfg.MicrosoftClientID = "test-client"
	cfg.MicrosoftRedirectURI = "http://127.0.0.1:0"
	p := microsoftTestProvider(cfg, srv.URL, &fakeOS{})
	_, err := p.Login(context.Background(), LoginRequest{Prompt: func(string) error { return nil }})
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("Login() = %v, want ErrCancelled", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = p.Login(ctx, LoginRequest{Prompt: loopbackPrompt(t, st)})
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("取消 ctx 的 Login() = %v, want ErrCancelled", err)
	}
}

func TestMicrosoftEmptyConfigUnavailable(t *testing.T) {
	cfg := config.Default()
	for _, tc := range []config.Launcher{cfg, func() config.Launcher { c := cfg; c.MicrosoftClientID = "id"; return c }(), func() config.Launcher { c := cfg; c.MicrosoftRedirectURI = "http://127.0.0.1:0"; return c }(), func() config.Launcher {
		c := cfg
		c.MicrosoftClientID = "id"
		c.MicrosoftRedirectURI = "http://example.com/cb"
		return c
	}()} {
		p := NewMicrosoftProvider(tc, &fakeOS{})
		if _, err := p.Login(context.Background(), LoginRequest{}); !errors.Is(err, ErrUnsupportedMethod) {
			t.Fatalf("配置不全应返回 ErrUnsupportedMethod, got %v", err)
		}
	}
}

func TestMicrosoftOpenURLFallback(t *testing.T) {
	st := &msTestState{}
	srv := newMicrosoftTestServer(t, st)
	defer srv.Close()
	os := &fakeOS{}
	cfg := config.Default()
	cfg.MicrosoftClientID = "test-client"
	cfg.MicrosoftRedirectURI = "http://127.0.0.1:0"
	p := microsoftTestProvider(cfg, srv.URL, os)
	// 无 Prompt 时通过 platform.OpenURL 打开授权页；用返回的 URL 模拟回调。
	go func() {
		// 等待 listener 启动与 OpenURL 被调用。
		for i := 0; i < 200; i++ {
			if os.openedURL() != "" {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		if raw := os.openedURL(); raw != "" {
			_ = loopbackPrompt(t, st)(raw)
		}
	}()
	_, err := p.Login(context.Background(), LoginRequest{})
	if err != nil {
		t.Fatalf("无 Prompt 时应经平台 OpenURL 完成登录: %v", err)
	}
}
