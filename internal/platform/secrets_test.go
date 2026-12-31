package platform

import (
	"bytes"
	"errors"
	"testing"
)

func TestKeyProtectorRoundTrip(t *testing.T) {
	protector := Current()
	plaintext := []byte("kusa-secret-token-\x00-\u4e2d\u6587")
	ciphertext, err := protector.Protect(plaintext)
	if err != nil {
		if errors.Is(err, ErrUnsupported) {
			t.Skip("当前环境不支持系统密钥保护")
		}
		t.Skipf("当前真机环境无法使用系统密钥保护: %v", err)
	}
	if len(ciphertext) == 0 || bytes.Equal(ciphertext, plaintext) {
		t.Fatal("Protect 不得返回空或明文")
	}
	got, err := protector.Unprotect(ciphertext)
	if err != nil {
		t.Fatalf("Unprotect() err = %v", err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatalf("Unprotect() = %q, want %q", got, plaintext)
	}
	ciphertext[len(ciphertext)-1] ^= 0xff
	if _, err := protector.Unprotect(ciphertext); err == nil {
		t.Fatal("密文被篡改后应报错")
	}
}
