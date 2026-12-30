package version

import "slices"

// Environment 是求值规则时已知的运行环境。
type Environment struct {
	// OS 是 "windows"、"darwin" 或 "linux"。
	OS string
	// Arch 是 "x64"、"arm64" 或 "x86"。
	Arch string
	// OSVersion 是系统版本，仅在规则限定了 version 时参与比较。
	OSVersion string
	// Features 是可选的游戏特性开关（如 has_custom_resolution）。
	Features map[string]bool
}

const (
	actionAllow    = "allow"
	actionDisallow = "disallow"
)

// Allowed 按 Mojang 规则判断一组规则是否放行当前环境。
//
// 语义：没有规则即放行；有规则时，从「默认拒绝」出发，
// 逐条命中就改写结论——allow 置为放行，disallow 置为拒绝。
func Allowed(rules []Rule, env Environment) bool {
	if len(rules) == 0 {
		return true
	}

	allowed := false
	for _, r := range rules {
		if !r.matches(env) {
			continue
		}
		switch r.Action {
		case actionAllow:
			allowed = true
		case actionDisallow:
			allowed = false
		}
	}
	return allowed
}

// osRuleAliases 返回清单规则里与当前 OS 等价的写法，与 NativeOSKeys 共用别名表。
func osRuleAliases(os string) []string {
	keys, err := NativeOSKeys(os)
	if err != nil {
		return []string{os, "unknown"}
	}
	return append(append([]string{}, keys...), "unknown")
}

// matches 判断单条规则的 OS 与 features 条件是否全满足。
func (r Rule) matches(env Environment) bool {
	if r.OS != nil {
		if r.OS.Name != "" && !slices.Contains(osRuleAliases(env.OS), r.OS.Name) {
			return false
		}
		if r.OS.Arch != "" && r.OS.Arch != env.Arch {
			return false
		}
		if r.OS.Version != "" && !matchOSVersion(r.OS.Version, env.OSVersion) {
			return false
		}
	}

	for name, want := range r.Features {
		if env.Features[name] != want {
			return false
		}
	}
	return true
}
