package version

import "regexp"

// matchOSVersion 用正则匹配规则里的 os.version。
//
// Mojang 清单使用带锚点的正则（如 ^10. 与 ^10.0.1904[5-9]），
// Windows 平台规则直接对系统版本做正则匹配。
// 非法正则视为不匹配，不让单个老清单阻断解析。
func matchOSVersion(rule, actual string) bool {
	if rule == "" {
		return true
	}
	re, err := regexp.Compile(rule)
	if err != nil {
		return false
	}
	return re.MatchString(actual)
}
