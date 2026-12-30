package analysis

import "strings"

// Scrub 把日志中的访问令牌替换为 ***，避免令牌落盘或进入事件。
//
// 离线令牌 "0" 与空串不是机密，替换会破坏日志，因此原样返回。
func Scrub(line, token string) string {
	if token == "" || token == "0" {
		return line
	}
	return strings.ReplaceAll(line, token, "***")
}
