package comp

import (
	"context"
	"encoding/binary"
	"fmt"

	"github.com/NoelOrin/kusa/internal/secrets"
)

// KeyProvider 提供 CurseForge API Key，来自构建注入密钥而非用户配置。
type KeyProvider interface {
	// CurseForgeAPIKey 返回可用的 key；未内置时返回 ErrAPIKeyMissing。
	CurseForgeAPIKey(ctx context.Context) (string, error)
}

// BuiltinKeyProvider 从构建注入密钥（或开发环境变量 KUSA_CURSEFORGE_API_KEY）读取 CurseForge API Key。
type BuiltinKeyProvider struct{}

// CurseForgeAPIKey 返回构建注入的 key；缺失时返回 ErrAPIKeyMissing。
func (BuiltinKeyProvider) CurseForgeAPIKey(context.Context) (string, error) {
	if key := secrets.CurseForgeAPIKeyValue(); key != "" {
		return key, nil
	}
	return "", fmt.Errorf("comp: 当前构建未内置 CurseForge API key: %w", ErrAPIKeyMissing)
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
