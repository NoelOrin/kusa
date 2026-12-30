package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newYggdrasilTestServer(t *testing.T, state *yggState) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, "/authserver/") {
			http.NotFound(w, r)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/authserver/authenticate":
			if body["username"] != "user" || body["password"] != "pass" {
				writeYggError(w, http.StatusForbidden, "ForbiddenOperationException", "凭据无效")
				return
			}
			agent, _ := body["agent"].(map[string]any)
			if agent["name"] != "minecraft" {
				writeYggError(w, http.StatusBadRequest, "IllegalArgumentException", "agent 缺失")
				return
			}
			writeYggAuth(w, state.accessToken, state.clientToken)
		case "/authserver/refresh":
			if body["accessToken"] != state.accessToken {
				writeYggError(w, http.StatusForbidden, "ForbiddenOperationException", "令牌已过期")
				return
			}
			state.accessToken += "-r"
			writeYggAuth(w, state.accessToken, state.clientToken)
		case "/authserver/validate":
			if body["accessToken"] != state.accessToken {
				writeYggError(w, http.StatusForbidden, "ForbiddenOperationException", "令牌已过期")
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case "/authserver/invalidate":
			state.invalidated = true
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
}

type yggState struct {
	accessToken string
	clientToken string
	invalidated bool
}

func writeYggAuth(w http.ResponseWriter, accessToken, clientToken string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"accessToken":     accessToken,
		"clientToken":     clientToken,
		"selectedProfile": map[string]string{"id": "550e8400e29b41d4a716446655440000", "name": "Alex"},
	})
}

func writeYggError(w http.ResponseWriter, code int, errName, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": errName, "errorMessage": msg})
}

func TestYggdrasilAuthenticate(t *testing.T) {
	st := &yggState{accessToken: "acc-1", clientToken: "cli-1"}
	srv := newYggdrasilTestServer(t, st)
	defer srv.Close()
	p := NewYggdrasilProvider(srv.URL)
	id, err := p.Login(context.Background(), LoginRequest{Username: "user", Password: "pass"})
	if err != nil {
		t.Fatal(err)
	}
	if id.Account.Method != MethodYggdrasil || id.Account.Username != "Alex" || id.Account.UUID != "550e8400-e29b-41d4-a716-446655440000" {
		t.Fatalf("Account = %+v", id.Account)
	}
	if id.Token.AccessToken != "acc-1" || id.Token.RefreshToken != "cli-1" || id.Token.Method != MethodYggdrasil {
		t.Fatalf("Token = %+v", id.Token)
	}
	if err := p.Validate(context.Background(), id.Token); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	// 外部登录请求的 Server 覆盖默认服务器。
	id2, err := p.Login(context.Background(), LoginRequest{Username: "user", Password: "pass", Server: srv.URL})
	if err != nil || id2.Token.AccessToken != "acc-1" {
		t.Fatalf("Server 覆盖失败: %+v, %v", id2, err)
	}
}

func TestYggdrasilInvalidCredentials(t *testing.T) {
	st := &yggState{accessToken: "acc", clientToken: "cli"}
	srv := newYggdrasilTestServer(t, st)
	defer srv.Close()
	_, err := NewYggdrasilProvider(srv.URL).Login(context.Background(), LoginRequest{Username: "user", Password: "wrong"})
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Login() = %v, want ErrInvalidCredentials", err)
	}
}

func TestYggdrasilRefreshAndValidateExpired(t *testing.T) {
	st := &yggState{accessToken: "acc", clientToken: "cli"}
	srv := newYggdrasilTestServer(t, st)
	defer srv.Close()
	p := NewYggdrasilProvider(srv.URL)
	tok := Token{AccessToken: "expired", RefreshToken: "cli", Method: MethodYggdrasil}
	if err := p.Validate(context.Background(), tok); !errors.Is(err, ErrTokenExpired) {
		t.Fatalf("Validate() = %v, want ErrTokenExpired", err)
	}
	if _, err := p.Refresh(context.Background(), tok); !errors.Is(err, ErrTokenExpired) {
		t.Fatalf("Refresh(expired) = %v, want ErrTokenExpired", err)
	}
	tok.AccessToken = "acc"
	id, err := p.Refresh(context.Background(), tok)
	if err != nil || id.Token.AccessToken != "acc-r" || id.Account.UUID != "550e8400-e29b-41d4-a716-446655440000" {
		t.Fatalf("Refresh() = %+v, %v", id, err)
	}
	if err := p.Invalidate(context.Background(), id.Token); err != nil || !st.invalidated {
		t.Fatalf("Invalidate() = %v, invalidated=%v", err, st.invalidated)
	}
}

func TestYggdrasilServerRejected(t *testing.T) {
	for _, srv := range []string{"", "http://example.com", "ftp://auth.example.com", "https://user:pass@auth.example.com"} {
		p := NewYggdrasilProvider(srv)
		if _, err := p.Login(context.Background(), LoginRequest{Username: "u", Password: "p"}); err == nil {
			t.Fatalf("服务器 %q 应被拒绝", srv)
		}
	}
}
