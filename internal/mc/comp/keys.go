package comp

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/NoelOrin/kusa/internal/store"
)

// KeyProvider 从 secrets/ 读取 CurseForge API key（OS 密钥环或加密文件）。
type KeyProvider interface {
	// CurseForgeAPIKey 返回可用的 key；未配置时返回 ErrAPIKeyMissing。
	CurseForgeAPIKey(ctx context.Context) (string, error)
}

// KeyProtector 是凭据加解密的窄接口，与 platform.KeyProtector 签名一致。
type KeyProtector interface {
	Protect(plaintext []byte) ([]byte, error)
	Unprotect(ciphertext []byte) ([]byte, error)
}

// SecretKeyProvider 是基于 store.PutSecret/GetSecret 的 CurseForge API key 存取实现。
type SecretKeyProvider struct {
	dir       string
	protector KeyProtector
}

// NewSecretKeyProvider 构造读写 dir 下加密凭据的 KeyProvider。
func NewSecretKeyProvider(dir string, protector KeyProtector) *SecretKeyProvider {
	return &SecretKeyProvider{dir: dir, protector: protector}
}

// CurseForgeAPIKey 读取并解密 CurseForge API key；文件不存在或为空返回 ErrAPIKeyMissing。
func (p *SecretKeyProvider) CurseForgeAPIKey(ctx context.Context) (string, error) {
	if p.protector == nil {
		return "", fmt.Errorf("comp: 读取 CurseForge API key: %w", store.ErrUnsupported)
	}
	raw, err := store.GetSecret(ctx, p.dir, p.protector, SecretCurseForgeAPIKey)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("comp: 读取 CurseForge API key: %w", ErrAPIKeyMissing)
		}
		return "", fmt.Errorf("comp: 读取 CurseForge API key: %w", err)
	}
	key := strings.TrimSpace(string(raw))
	if key == "" {
		return "", fmt.Errorf("comp: CurseForge API key 为空: %w", ErrAPIKeyMissing)
	}
	return key, nil
}

// SetCurseForgeAPIKey 加密写入 CurseForge API key；空白 key 返回 ErrInvalid。
func (p *SecretKeyProvider) SetCurseForgeAPIKey(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("comp: CurseForge API key 不能为空: %w", ErrInvalid)
	}
	if p.protector == nil {
		return fmt.Errorf("comp: 写入 CurseForge API key: %w", store.ErrUnsupported)
	}
	if err := store.PutSecret(ctx, p.dir, p.protector, SecretCurseForgeAPIKey, []byte(key)); err != nil {
		return fmt.Errorf("comp: 写入 CurseForge API key: %w", err)
	}
	return nil
}

// Murmur2Fingerprint 计算 CurseForge 文件指纹：seed=1 的 MurmurHash2，取 31 位非负值。
func Murmur2Fingerprint(data []byte) uint32 {
	const m = 0x5bd1e995
	const r = 24
	h := uint32(1) ^ uint32(len(data))
	i := 0
	for i+4 <= len(data) {
		k := binary.LittleEndian.Uint32(data[i:])
		k *= m
		k ^= k >> r
		k *= m
		h *= m
		h ^= k
		i += 4
	}
	switch len(data) - i {
	case 3:
		h ^= uint32(data[i+2]) << 16
		fallthrough
	case 2:
		h ^= uint32(data[i+1]) << 8
		fallthrough
	case 1:
		h ^= uint32(data[i])
		h *= m
	}
	h ^= h >> 13
	h *= m
	h ^= h >> 15
	return h & 0x7fffffff
}
