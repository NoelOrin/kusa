package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// KeyProtector 是凭据加解密的窄接口，与 platform.KeyProtector 签名一致。
type KeyProtector interface {
	Protect(plaintext []byte) ([]byte, error)
	Unprotect(ciphertext []byte) ([]byte, error)
}

// ErrUnsupported 等价于 platform.ErrUnsupported：系统密钥环或 Protector 不可用时返回。
// 底层 Protector 返回的对应错误会经 %w 原样透传。
var ErrUnsupported = errors.New("store: 凭据保护能力不可用")

// PutSecret 加密后写入 dir/<key>.enc；protector 不可用时明确报错，绝不降级明文。
func PutSecret(ctx context.Context, dir string, p KeyProtector, key string, value []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name, err := secretFileName(key)
	if err != nil {
		return err
	}
	if p == nil {
		return fmt.Errorf("store: 写入凭据 %q: %w", key, ErrUnsupported)
	}
	ciphertext, err := p.Protect(value)
	if err != nil {
		return fmt.Errorf("store: 加密凭据 %q: %w", key, err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("store: 创建 secrets 目录失败: %w", err)
	}
	if err := writeFileAtomic(dir, name, ciphertext, 0o600); err != nil {
		return fmt.Errorf("store: 写入凭据 %q: %w", key, err)
	}
	return nil
}

// GetSecret 读取并解密 dir/<key>.enc；protector 不可用时明确报错。
func GetSecret(ctx context.Context, dir string, p KeyProtector, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name, err := secretFileName(key)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, fmt.Errorf("store: 读取凭据 %q: %w", key, ErrUnsupported)
	}
	path := filepath.Join(dir, name)
	ciphertext, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("store: 读取凭据 %q: %w", key, err)
	}
	plaintext, err := p.Unprotect(ciphertext)
	if err != nil {
		return nil, fmt.Errorf("store: 解密凭据 %q: %w", key, err)
	}
	return plaintext, nil
}

// secretFileName 限制 key 为安全单段文件名，防止路径穿越。
func secretFileName(key string) (string, error) {
	if key == "" || key == "." || key == ".." || strings.ContainsAny(key, "/\\") {
		return "", fmt.Errorf("store: 非法凭据 key %q", key)
	}
	for _, r := range key {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.'
		if !ok {
			return "", fmt.Errorf("store: 非法凭据 key %q", key)
		}
	}
	return key + ".enc", nil
}
