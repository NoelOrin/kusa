// Package auth 提供 kusa 的账号认证、令牌管理与皮肤能力。
//
// 职责：离线、Microsoft OAuth、Yggdrasil 三类账号的登录、校验与刷新，
// 账号元数据与加密凭据的读写编排，以及皮肤查询与上传。边界：不启动游戏、
// 不读写实例，也不依赖 ui；mc/launch 单向依赖本包，通过 Identity.TokenFields()
// 取得注入启动参数的字段。
package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	// ErrInvalidCredentials 表示账号或密码错误。
	ErrInvalidCredentials = errors.New("auth: 凭据无效")
	// ErrTokenExpired 表示访问令牌已过期或刷新失败。
	ErrTokenExpired = errors.New("auth: 令牌已过期")
	// ErrCancelled 表示用户在登录流程中取消或关闭了回调。
	ErrCancelled = errors.New("auth: 用户取消登录")
	// ErrUnsupportedMethod 表示认证方式未实现、未配置或当前账号不支持该操作。
	ErrUnsupportedMethod = errors.New("auth: 不支持的认证方式")
	// ErrSecretStore 表示凭据存储不可用、解密失败或密文无法解析。
	ErrSecretStore = errors.New("auth: 凭据存储不可用或解密失败")
	// ErrAccountNotFound 表示账号元数据不存在。
	ErrAccountNotFound = errors.New("auth: 账号不存在")
)

// Method 标识账号认证方式。
type Method string

const (
	// MethodOffline 表示离线账号。
	MethodOffline Method = "offline"
	// MethodMicrosoft 表示 Microsoft 正版账号。
	MethodMicrosoft Method = "microsoft"
	// MethodYggdrasil 表示 Yggdrasil 第三方认证账号。
	MethodYggdrasil Method = "yggdrasil"
)

// Account 只含公开账号元数据，禁止存放令牌或密码；持久化于 state.db。
type Account struct {
	// ID 是账号唯一标识，默认与规范化 UUID 相同。
	ID string
	// Method 是认证方式。
	Method Method
	// Username 是玩家名。
	Username string
	// UUID 是带连字符的标准 UUID 字符串。
	UUID string
	// XUID 是 Xbox Live 用户哈希。
	XUID string
	// SkinURL 是当前皮肤纹理地址。
	SkinURL string
	// CapeURL 是当前披风纹理地址。
	CapeURL string
	// Server 是 Yggdrasil 认证服务器根地址。
	Server string
	// CreatedAt 是首次登录时间。
	CreatedAt time.Time
	// LastLogin 是最近一次登录或刷新时间。
	LastLogin time.Time
}

// Token 只存在于内存与 secrets/ 加密文件，不进入账号元数据。
type Token struct {
	// AccessToken 是访问令牌；离线账号固定为 "0"。
	AccessToken string
	// RefreshToken 是刷新令牌；离线账号为空。
	RefreshToken string
	// ExpiresAt 是访问令牌过期时间；零值表示无明确过期时间。
	ExpiresAt time.Time
	// Method 是令牌所属认证方式。
	Method Method
}

// Identity 是传给 mc/launch 的最小身份快照。
type Identity struct {
	// Account 是公开账号元数据。
	Account Account
	// Token 是当前访问令牌。
	Token Token
}

// TokenFields 返回启动参数所需的身份字段，纯函数且不改变身份。
//
// 除 accessToken 与 authSession 外，其余字段不包含令牌内容；
// Microsoft 账号的 userType 为 mojang，其余为 legacy。
func (id Identity) TokenFields() (playerName, uuid, accessToken, xuid, userType, clientID, authSession string) {
	playerName = id.Account.Username
	uuid = strings.ToLower(strings.ReplaceAll(id.Account.UUID, "-", ""))
	accessToken = id.Token.AccessToken
	xuid = id.Account.XUID
	userType = "legacy"
	if id.Account.Method == MethodMicrosoft {
		userType = "mojang"
	}
	clientID = ""
	authSession = id.Token.AccessToken
	return
}

// LoginRequest 是登录入口参数。
type LoginRequest struct {
	// Username 是用户名；离线账号为玩家名，Yggdrasil 为账号名。
	Username string
	// Password 是 Yggdrasil 密码；其他方式忽略。
	Password string
	// Server 覆盖默认 Yggdrasil 服务器；为空使用 Provider 配置。
	Server string
	// Prompt 在 Microsoft 登录时接收授权 URL；为空则调用系统浏览器。
	Prompt func(url string) error
	// OnDeviceCode 非空时 Microsoft 登录走设备代码流，并在等待授权时回调展示用户代码。
	OnDeviceCode func(DeviceCodePrompt)
}

// DeviceCodePrompt 是 Microsoft 设备代码流展示给用户的验证信息。
type DeviceCodePrompt struct {
	// UserCode 是用户在验证页输入的代码。
	UserCode string
	// VerificationURL 是用户打开并输入代码的验证地址。
	VerificationURL string
}

// Provider 是单个认证方式的实现。
type Provider interface {
	// Method 返回认证方式。
	Method() Method
	// Login 执行登录并返回身份快照。
	Login(ctx context.Context, req LoginRequest) (Identity, error)
	// Refresh 用刷新令牌换取新的访问令牌并重新获取账号信息。
	Refresh(ctx context.Context, tok Token) (Identity, error)
	// Validate 校验访问令牌；过期返回包装 ErrTokenExpired 的错误。
	Validate(ctx context.Context, tok Token) error
}

// Validate 用给定 Provider 校验令牌。
func Validate(ctx context.Context, p Provider, tok Token) error {
	if p == nil {
		return fmt.Errorf("auth: 校验令牌: %w", ErrUnsupportedMethod)
	}
	return p.Validate(ctx, tok)
}

// Refresh 用给定 Provider 刷新令牌并返回新的身份快照。
func Refresh(ctx context.Context, p Provider, tok Token) (Identity, error) {
	if p == nil {
		return Identity{}, fmt.Errorf("auth: 刷新令牌: %w", ErrUnsupportedMethod)
	}
	return p.Refresh(ctx, tok)
}
