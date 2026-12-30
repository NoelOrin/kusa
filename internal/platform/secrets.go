package platform

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	keychainService = "kusa.keyprotector"
	keychainAccount = "kusa-master"
	secretVersionV1 = 1
)

// darwinKeychainMasterKey 从 macOS Keychain 读取或首次创建 AES-256 主密钥。
func darwinKeychainMasterKey() ([]byte, error) {
	if err := guardOS("darwin"); err != nil {
		return nil, err
	}
	const timeout = 5 * time.Second
	out, err := runCommandOutput(context.Background(), timeout, "security", "find-generic-password",
		"-a", keychainAccount, "-s", keychainService, "-w")
	if err == nil {
		key, decErr := hex.DecodeString(strings.TrimSpace(out))
		if decErr != nil || len(key) != 32 {
			return nil, fmt.Errorf("platform: Keychain 主密钥格式无效")
		}
		return key, nil
	}
	if !strings.Contains(err.Error(), "could not be found") && !strings.Contains(err.Error(), "exit status 44") {
		return nil, fmt.Errorf("platform: 读取 Keychain 主密钥: %w", err)
	}
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, fmt.Errorf("platform: 生成主密钥: %w", err)
	}
	hexKey := hex.EncodeToString(key)
	if _, err := runCommandOutput(context.Background(), timeout, "security", "add-generic-password",
		"-U", "-a", keychainAccount, "-s", keychainService, "-w", hexKey, "-T", "/usr/bin/security"); err != nil {
		return nil, fmt.Errorf("platform: 保存 Keychain 主密钥: %w", err)
	}
	return key, nil
}

// darwinKeychainProtect 使用 Keychain 主密钥与 AES-256-GCM 保护明文。
//
// 密文格式：1 字节版本 + 12 字节随机 nonce + GCM 密文。
func darwinKeychainProtect(plaintext []byte) ([]byte, error) {
	key, err := darwinKeychainMasterKey()
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("platform: 创建 AES cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("platform: 创建 GCM: %w", err)
	}
	blob := make([]byte, 1+gcm.NonceSize())
	blob[0] = secretVersionV1
	if _, err := io.ReadFull(rand.Reader, blob[1:]); err != nil {
		return nil, fmt.Errorf("platform: 生成随机 nonce: %w", err)
	}
	return gcm.Seal(blob, blob[1:], plaintext, nil), nil
}

// darwinKeychainUnprotect 用 Keychain 主密钥解密受保护数据。
func darwinKeychainUnprotect(ciphertext []byte) ([]byte, error) {
	if len(ciphertext) < 1+12 || ciphertext[0] != secretVersionV1 {
		return nil, fmt.Errorf("platform: 不支持的密钥密文版本或长度")
	}
	key, err := darwinKeychainMasterKey()
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("platform: 创建 AES cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("platform: 创建 GCM: %w", err)
	}
	plaintext, err := gcm.Open(nil, ciphertext[1:1+gcm.NonceSize()], ciphertext[1+gcm.NonceSize():], nil)
	if err != nil {
		return nil, fmt.Errorf("platform: 解密密钥数据失败: %w", err)
	}
	return plaintext, nil
}
