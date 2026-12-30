package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// xorProtector 是可逆的测试用 KeyProtector，带 magic 头识别损坏密文。
type xorProtector struct{ key byte }

func (x xorProtector) Protect(plaintext []byte) ([]byte, error) {
	out := append([]byte("KUSA"), plaintext...)
	for i := range out {
		out[i] ^= x.key
	}
	return out, nil
}

func (x xorProtector) Unprotect(ciphertext []byte) ([]byte, error) {
	out := append([]byte(nil), ciphertext...)
	for i := range out {
		out[i] ^= x.key
	}
	if len(out) < 4 || string(out[:4]) != "KUSA" {
		return nil, errors.New("bad magic")
	}
	return out[4:], nil
}

type unsupportedProtector struct{}

func (unsupportedProtector) Protect([]byte) ([]byte, error)   { return nil, ErrUnsupported }
func (unsupportedProtector) Unprotect([]byte) ([]byte, error) { return nil, ErrUnsupported }

func TestPutGetSecret(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "secrets")
	p := xorProtector{key: 0x5a}
	want := []byte("cf-key-do-not-store-in-plaintext")
	if err := PutSecret(ctx, dir, p, "curseforge", want); err != nil {
		t.Fatalf("PutSecret() 出错: %v", err)
	}
	path := filepath.Join(dir, "curseforge.enc")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("密文文件未创建: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("密文文件权限 = %o, want 600", info.Mode().Perm())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, want) {
		t.Fatal("明文出现在 secrets 文件中")
	}
	got, err := GetSecret(ctx, dir, p, "curseforge")
	if err != nil {
		t.Fatalf("GetSecret() 出错: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("GetSecret() = %q, want %q", got, want)
	}
}

func TestGetSecretRejectsCorruptCiphertext(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "broken.enc"), []byte{0, 1, 2}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := GetSecret(ctx, dir, xorProtector{key: 0x5a}, "broken"); err == nil {
		t.Fatal("损坏密文应报错")
	}
}

func TestSecretsRequireProtector(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := PutSecret(ctx, dir, nil, "k", []byte("v")); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("PutSecret(nil) = %v, want ErrUnsupported", err)
	}
	if _, err := GetSecret(ctx, dir, nil, "k"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("GetSecret(nil) = %v, want ErrUnsupported", err)
	}
	if err := PutSecret(ctx, dir, unsupportedProtector{}, "k", []byte("v")); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("不支持的 Protector = %v, want ErrUnsupported", err)
	}
	if _, err := os.ReadFile(filepath.Join(dir, "k.enc")); !os.IsNotExist(err) {
		t.Fatalf("Protector 不可用时不应落盘: %v", err)
	}
}

func TestSecretKeyRejectsTraversal(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	p := xorProtector{key: 1}
	for _, key := range []string{"", ".", "..", "../escape", "a/b", "a\\b"} {
		if err := PutSecret(ctx, dir, p, key, []byte("v")); err == nil {
			t.Fatalf("非法 key %q 应被拒绝", key)
		}
	}
}
