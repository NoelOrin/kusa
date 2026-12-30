package auth

import (
	"context"
	"crypto/sha1"
	"fmt"
	"strings"
	"time"
)

// offlineUUIDNamespace 是 UUIDv5 的 NameSpaceURL 字节表示。
var offlineUUIDNamespace = [16]byte{
	0x6b, 0xa7, 0xb8, 0x11, 0x9d, 0xad, 0x11, 0xd1,
	0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8,
}

// OfflineUUID 按 UUIDv5(NameSpaceURL, "offline:"+name) 生成离线账号的确定性 UUID。
func OfflineUUID(name string) string {
	h := sha1.New()
	h.Write(offlineUUIDNamespace[:])
	h.Write([]byte("offline:" + name))
	sum := h.Sum(nil)
	var u [16]byte
	copy(u[:], sum[:16])
	u[6] = (u[6] & 0x0f) | 0x50
	u[8] = (u[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16])
}

// OfflineProvider 实现离线账号登录，不访问网络。
type OfflineProvider struct{}

// NewOfflineProvider 创建离线认证 Provider。
func NewOfflineProvider() *OfflineProvider {
	return &OfflineProvider{}
}

// Method 返回离线认证方式。
func (*OfflineProvider) Method() Method {
	return MethodOffline
}

// Login 用用户名生成确定性离线 UUID 与固定访问令牌。
func (*OfflineProvider) Login(ctx context.Context, req LoginRequest) (Identity, error) {
	if err := ctx.Err(); err != nil {
		return Identity{}, fmt.Errorf("auth: 离线登录已取消: %w", err)
	}
	name := strings.TrimSpace(req.Username)
	if name == "" {
		return Identity{}, fmt.Errorf("auth: 离线用户名不能为空: %w", ErrInvalidCredentials)
	}
	now := time.Now().UTC()
	uuid := OfflineUUID(name)
	return Identity{
		Account: Account{
			ID:        uuid,
			Method:    MethodOffline,
			Username:  name,
			UUID:      uuid,
			CreatedAt: now,
			LastLogin: now,
		},
		Token: Token{AccessToken: "0", Method: MethodOffline},
	}, nil
}

// Refresh 对离线账号返回 ErrUnsupportedMethod。
func (*OfflineProvider) Refresh(context.Context, Token) (Identity, error) {
	return Identity{}, fmt.Errorf("auth: 离线账号不支持刷新: %w", ErrUnsupportedMethod)
}

// Validate 校验离线令牌是否为本包签发的固定令牌。
func (*OfflineProvider) Validate(_ context.Context, tok Token) error {
	if tok.Method != MethodOffline || tok.AccessToken != "0" {
		return fmt.Errorf("auth: 离线令牌无效: %w", ErrTokenExpired)
	}
	return nil
}
