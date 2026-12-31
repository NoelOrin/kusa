package auth

import (
	"strings"
)

// normalizeUUID 把 32 位十六进制 id 规范化为小写带连字符 UUID。
func normalizeUUID(raw string) string {
	s := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(raw), "-", ""))
	if len(s) != 32 {
		return raw
	}
	return s[0:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:32]
}

// isLoopbackHost 判断主机名是否为本地回环地址。
func isLoopbackHost(host string) bool {
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}
