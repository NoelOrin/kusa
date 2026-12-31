package log

import (
	"regexp"
	"strings"
)

const secretFieldNames = `(?:access[_-]?[Tt]oken|refresh[_-]?[Tt]oken|authorization|password|passwd|client[_-]?[Ss]ecret|api[_-]?[Kk]ey)`

var (
	secretQuotedPattern = regexp.MustCompile(`(?i)(` + secretFieldNames + `"?\s*[:=]\s*)(?:"[^"\r\n]*"|'[^'\r\n]*')`)
	secretPlainPattern  = regexp.MustCompile(`(?i)(` + secretFieldNames + `"?)(?:\s*[:=]\s*|\s+)[^\s"',;\r\n]+`)
)

// Scrub 替换文本中的已知机密、凭据字段值及用户主目录，用于日志落盘与导出。
// 空串与离线令牌 "0" 不是机密，忽略。
func Scrub(text, home string, secrets ...string) string {
	for _, s := range secrets {
		if s == "" || s == "0" {
			continue
		}
		text = strings.ReplaceAll(text, s, "***")
	}
	text = secretQuotedPattern.ReplaceAllString(text, "$1\"***\"")
	text = secretPlainPattern.ReplaceAllString(text, "$1: ***")
	if home != "" {
		text = strings.ReplaceAll(text, home, "~")
	}
	return text
}
