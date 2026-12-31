package comp

import (
	"context"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"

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
	stream := newMurmur2Stream(uint32(len(data)))
	stream.Write(data)
	return stream.Sum()
}

// murmur2Stream 是流式 MurmurHash2：初始化时需给出完整长度，按任意分块写入。
type murmur2Stream struct {
	h     uint32
	tail  [4]byte
	ntail int
}

func newMurmur2Stream(size uint32) *murmur2Stream {
	return &murmur2Stream{h: 1 ^ size}
}

func (s *murmur2Stream) Write(p []byte) {
	const m = 0x5bd1e995
	const r = 24
	if s.ntail > 0 {
		need := 4 - s.ntail
		if len(p) < need {
			copy(s.tail[s.ntail:], p)
			s.ntail += len(p)
			return
		}
		copy(s.tail[s.ntail:], p[:need])
		k := binary.LittleEndian.Uint32(s.tail[:])
		k *= m
		k ^= k >> r
		k *= m
		s.h *= m
		s.h ^= k
		p = p[need:]
		s.ntail = 0
	}
	i := 0
	for ; i+4 <= len(p); i += 4 {
		k := binary.LittleEndian.Uint32(p[i:])
		k *= m
		k ^= k >> r
		k *= m
		s.h *= m
		s.h ^= k
	}
	if rem := len(p) - i; rem > 0 {
		copy(s.tail[:rem], p[i:])
		s.ntail = rem
	}
}

func (s *murmur2Stream) Sum() uint32 {
	const m = 0x5bd1e995
	h := s.h
	switch s.ntail {
	case 3:
		h ^= uint32(s.tail[2]) << 16
		fallthrough
	case 2:
		h ^= uint32(s.tail[1]) << 8
		fallthrough
	case 1:
		h ^= uint32(s.tail[0])
		h *= m
	}
	h ^= h >> 13
	h *= m
	h ^= h >> 15
	return h & 0x7fffffff
}

// FingerprintFile 单次顺序读取文件，同时计算 SHA1 与 CurseForge Murmur2 指纹。
//
// 结果与整文件读入内存后计算一致，但只占固定大小的读缓冲，避免大 modpack 检查更新时的大量临时分配。
func FingerprintFile(path string) (string, uint32, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	h := sha1.New()
	stream := newMurmur2Stream(uint32(info.Size()))
	buf := make([]byte, 64*1024)
	for {
		n, readErr := f.Read(buf)
		if n > 0 {
			_, _ = h.Write(buf[:n])
			stream.Write(buf[:n])
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return "", 0, readErr
		}
	}
	return hex.EncodeToString(h.Sum(nil)), stream.Sum(), nil
}
