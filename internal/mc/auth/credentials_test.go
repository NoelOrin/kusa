package auth

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/platform"
)

func TestCredentialStoreRoundTripAndMode(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "secrets")
	s := NewCredentialStore(dir, newFakeKeyProtector(1))
	tok := Token{AccessToken: "plain-access-777", RefreshToken: "plain-refresh-888", ExpiresAt: time.Now().Add(time.Hour), Method: MethodMicrosoft}
	if err := s.Save(context.Background(), "m-1", tok); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "m-1.enc")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("文件权限 = %o, want 600", info.Mode().Perm())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "plain-access-777") || strings.Contains(string(raw), "plain-refresh-888") {
		t.Fatal("密文文件出现明文令牌")
	}
	got, err := s.Load(context.Background(), "m-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.AccessToken != tok.AccessToken || got.RefreshToken != tok.RefreshToken || got.Method != tok.Method || !got.ExpiresAt.Equal(tok.ExpiresAt) {
		t.Fatalf("Load() = %+v, want %+v", got, tok)
	}
	list, err := s.List(context.Background())
	if err != nil || len(list) != 1 || list[0] != "m-1" {
		t.Fatalf("List() = %v, %v", list, err)
	}
	if err := s.Delete(context.Background(), "m-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("删除后文件仍存在: %v", err)
	}
	// 重复删除保持幂等。
	if err := s.Delete(context.Background(), "m-1"); err != nil {
		t.Fatal(err)
	}
}

func TestCredentialStoreWrongKey(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "secrets")
	tok := Token{AccessToken: "secret", Method: MethodMicrosoft}
	if err := NewCredentialStore(dir, newFakeKeyProtector(1)).Save(context.Background(), "a", tok); err != nil {
		t.Fatal(err)
	}
	if _, err := NewCredentialStore(dir, newFakeKeyProtector(2)).Load(context.Background(), "a"); !errors.Is(err, ErrSecretStore) {
		t.Fatalf("Load() = %v, want ErrSecretStore", err)
	}
}

func TestCredentialStoreUnsupported(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "secrets")
	s := NewCredentialStore(dir, unsupportedProtector{})
	err := s.Save(context.Background(), "a", Token{AccessToken: "secret"})
	if !errors.Is(err, ErrSecretStore) || !errors.Is(err, platform.ErrUnsupported) {
		t.Fatalf("Save() = %v, want ErrSecretStore + platform.ErrUnsupported", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("不支持时不得产生明文或密文文件: %v", entries)
	}
}

func TestCredentialStoreAtomicOverwrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "secrets")
	s := NewCredentialStore(dir, newFakeKeyProtector(3))
	for _, v := range []string{"first", "second", "third"} {
		if err := s.Save(context.Background(), "a", Token{AccessToken: v}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Load(context.Background(), "a")
	if err != nil || got.AccessToken != "third" {
		t.Fatalf("Load() = %+v, %v", got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "a.enc" {
		t.Fatalf("目录残留临时文件: %v, %v", entries, err)
	}
}

func TestCredentialStoreIllegalID(t *testing.T) {
	s := NewCredentialStore(t.TempDir(), newFakeKeyProtector(4))
	for _, id := range []string{"", ".", "..", "../escape", "a/b", "a\\b"} {
		if err := s.Save(context.Background(), id, Token{}); err == nil {
			t.Fatalf("非法 id %q 应报错", id)
		}
		if err := s.Delete(context.Background(), id); err == nil {
			t.Fatalf("非法 id %q 删除应报错", id)
		}
	}
}

func TestCredentialStoreCorruptPlaintext(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "secrets")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(Token{AccessToken: "plain", Method: MethodOffline})
	if err := os.WriteFile(filepath.Join(dir, "a.enc"), body, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewCredentialStore(dir, newFakeKeyProtector(5)).Load(context.Background(), "a"); !errors.Is(err, ErrSecretStore) {
		t.Fatalf("Load() = %v, want ErrSecretStore", err)
	}
}
