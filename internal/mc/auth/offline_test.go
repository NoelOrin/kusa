package auth

import (
	"context"
	"errors"
	"testing"
)

func TestOfflineProviderEnforcesUsernameLength(t *testing.T) {
	p := NewOfflineProvider()
	for _, name := range []string{"a", "ab", "12345678901234567"} {
		if _, err := p.Login(context.Background(), LoginRequest{Username: name}); !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("用户名 %q 应被拒绝，得到 %v", name, err)
		}
	}
	for _, name := range []string{"abc", "1234567890123456", "  abc  ", "小明同学"} {
		if _, err := p.Login(context.Background(), LoginRequest{Username: name}); err != nil {
			t.Errorf("用户名 %q 应可登录，得到 %v", name, err)
		}
	}
	if ValidOfflineUsername("a") || ValidOfflineUsername("12345678901234567") || !ValidOfflineUsername("abc") {
		t.Fatal("ValidOfflineUsername 边界不符")
	}
}

func TestOfflineProviderLogin(t *testing.T) {
	p := NewOfflineProvider()
	if p.Method() != MethodOffline {
		t.Fatalf("Method() = %q", p.Method())
	}
	if _, err := p.Login(context.Background(), LoginRequest{Username: "  "}); err == nil {
		t.Fatal("空用户名应报错")
	}
	id, err := p.Login(context.Background(), LoginRequest{Username: " Notch "})
	if err != nil {
		t.Fatal(err)
	}
	if id.Account.Username != "Notch" || id.Account.UUID != OfflineUUID("Notch") || id.Account.Method != MethodOffline {
		t.Fatalf("Account = %+v", id.Account)
	}
	if id.Token.AccessToken != "0" || id.Token.Method != MethodOffline || !id.Token.ExpiresAt.IsZero() {
		t.Fatalf("Token = %+v", id.Token)
	}
	if id.Account.CreatedAt.IsZero() || id.Account.LastLogin.IsZero() {
		t.Fatal("登录时间未填充")
	}
	if err := p.Validate(context.Background(), id.Token); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	if _, err := p.Refresh(context.Background(), id.Token); !errors.Is(err, ErrUnsupportedMethod) {
		t.Fatalf("Refresh() = %v, want ErrUnsupportedMethod", err)
	}
}
