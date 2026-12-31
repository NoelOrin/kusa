// Package secrets 保存发布构建注入的密钥。
//
// 发布构建在 CI 通过 -ldflags -X 注入；为空时（开发构建）回退读取 KUSA_* 环境变量。
// 这两类密钥都不进配置文件、不在界面上提供输入框。
package secrets

import (
	"os"
	"strings"
)

var (
	// MSClientID 是 Microsoft OAuth 应用 ID，发布构建经 -ldflags -X 注入。
	MSClientID = ""
	// CurseForgeAPIKey 是 CurseForge API Key，发布构建经 -ldflags -X 注入。
	CurseForgeAPIKey = ""
)

// MSClientIDValue 返回生效的 Microsoft OAuth Client ID；未注入且未设环境变量时为空。
func MSClientIDValue() string {
	return resolve(MSClientID, "KUSA_MS_CLIENT_ID")
}

// CurseForgeAPIKeyValue 返回生效的 CurseForge API Key；未注入且未设环境变量时为空。
func CurseForgeAPIKeyValue() string {
	return resolve(CurseForgeAPIKey, "KUSA_CURSEFORGE_API_KEY")
}

// resolve 优先返回构建注入值，否则回退读环境变量。
func resolve(injected, env string) string {
	if v := strings.TrimSpace(injected); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv(env))
}
