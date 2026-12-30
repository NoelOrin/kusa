package analysis

import "strings"

// Cause 是崩溃原因分类；文案由 UI i18n 映射。
type Cause string

const (
	// CauseOutOfMemory 表示 Java 堆或元空间耗尽。
	CauseOutOfMemory Cause = "out_of_memory"
	// CauseUnsupportedClassVersion 表示 Java 版本过低。
	CauseUnsupportedClassVersion Cause = "unsupported_class_version"
	// CauseMissingLibrary 表示缺少类或库。
	CauseMissingLibrary Cause = "missing_library"
	// CauseNativeLibrary 表示 native 库加载失败。
	CauseNativeLibrary Cause = "native_library"
	// CauseModConflict 表示 mod 解析或依赖冲突。
	CauseModConflict Cause = "mod_conflict"
	// CauseAuthExpired 表示身份认证失效。
	CauseAuthExpired Cause = "auth_expired"
	// CauseCorruptWorld 表示存档或区块损坏。
	CauseCorruptWorld Cause = "corrupt_world"
	// CauseUnknown 表示无法归类。
	CauseUnknown Cause = "unknown"
)

// Diagnosis 是崩溃诊断结果：原因 + 支撑证据。
type Diagnosis struct {
	// Cause 是判定的原因。
	Cause Cause
	// Evidence 是匹配到的原始行（崩溃报告优先，其后是日志）。
	Evidence []string
}

type causeRule struct {
	cause   Cause
	needles []string
}

// causeRules 顺序即优先级：越具体的原因越靠前。
var causeRules = []causeRule{
	{CauseOutOfMemory, []string{"outofmemoryerror", "gc overhead limit exceeded", "java heap space", "direct buffer memory", "metaspace"}},
	{CauseUnsupportedClassVersion, []string{"unsupportedclassversionerror", "compiled by a more recent version of the java runtime", "class file version", "unsupported major.minor version"}},
	{CauseNativeLibrary, []string{"unsatisfiedlinkerror", "failed to load native library", "could not load library", "glfw error", "exception_access_violation", "libgl"}},
	{CauseModConflict, []string{"modresolutionexception", "incompatible mod", "mod resolution", "duplicate mod", "missing or unsupported mandatory dependencies", "modloadingexception", "failed to load mods"}},
	{CauseMissingLibrary, []string{"noclassdeffounderror", "classnotfoundexception", "could not find or load main class", "nosuchmethoderror", "nosuchfielderror"}},
	{CauseAuthExpired, []string{"invalid token", "invalidtoken", "authenticationexception", "invalid session", "failed to log in", "failed to verify username", "401 unauthorized"}},
	{CauseCorruptWorld, []string{"corrupt", "chunk file", "region file", "level.dat", "failed to load level", "exception reading"}},
}

const maxEvidence = 20

func matchCause(text string) (Cause, bool) {
	lower := strings.ToLower(text)
	for _, rule := range causeRules {
		for _, needle := range rule.needles {
			if strings.Contains(lower, needle) {
				return rule.cause, true
			}
		}
	}
	return CauseUnknown, false
}

// Diagnose 根据日志行与崩溃报告尾部判定崩溃原因。
//
// 崩溃报告（crashReportTail）中的命中优先于普通日志决定原因；
// 证据按崩溃报告在前、日志在后的顺序收集，去重并截断。
func Diagnose(lines []Line, crashReportTail []string) Diagnosis {
	var reportCause Cause
	reportHit := false
	for _, raw := range crashReportTail {
		if c, ok := matchCause(raw); ok {
			if !reportHit {
				reportCause = c
				reportHit = true
			}
			// 同一份崩溃报告里若出现更高优先级原因，按优先级裁定。
			if causePriority(c) < causePriority(reportCause) {
				reportCause = c
			}
		}
	}

	chosen := CauseUnknown
	if reportHit {
		chosen = reportCause
	} else {
		bestPriority := len(causeRules)
		for _, ln := range lines {
			if c, ok := matchCause(lineText(ln)); ok {
				if p := causePriority(c); p < bestPriority {
					bestPriority = p
					chosen = c
				}
			}
		}
	}
	if chosen == CauseUnknown {
		return Diagnosis{Cause: CauseUnknown}
	}

	var evidence []string
	seen := make(map[string]bool)
	add := func(s string) {
		if s == "" || seen[s] || len(evidence) >= maxEvidence {
			return
		}
		seen[s] = true
		evidence = append(evidence, s)
	}
	for _, raw := range crashReportTail {
		if c, ok := matchCause(raw); ok && c == chosen {
			add(raw)
		}
	}
	for _, ln := range lines {
		text := lineText(ln)
		if c, ok := matchCause(text); ok && c == chosen {
			add(text)
		}
	}
	return Diagnosis{Cause: chosen, Evidence: evidence}
}

func causePriority(c Cause) int {
	for i, rule := range causeRules {
		if rule.cause == c {
			return i
		}
	}
	return len(causeRules)
}

func lineText(ln Line) string {
	if ln.Raw != "" {
		return ln.Raw
	}
	return ln.Message
}
