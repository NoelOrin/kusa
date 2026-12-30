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

// causeDef 是一条结构化崩溃规则：原因 ID、建议 ID 与小写匹配关键词。
type causeDef struct {
	cause   Cause
	advice  string
	needles []string
}

// causeCatalog 是全部崩溃原因目录；顺序即优先级，越具体的原因越靠前。
var causeCatalog = []causeDef{
	// 保留原有七类 ID，保证历史崩溃记录仍可解释。
	{CauseOutOfMemory, "memory", []string{"outofmemoryerror", "gc overhead limit exceeded", "java heap space", "direct buffer memory", "metaspace"}},
	{CauseUnsupportedClassVersion, "java_version", []string{"unsupportedclassversionerror", "compiled by a more recent version of the java runtime", "class file version", "unsupported major.minor version"}},
	{CauseModConflict, "mod_conflict", []string{"modresolutionexception", "incompatible mod", "mod resolution", "duplicate mod", "missing or unsupported mandatory dependencies", "modloadingexception", "failed to load mods"}},
	{CauseAuthExpired, "auth", []string{"invalid token", "invalidtoken", "authenticationexception", "invalid session", "failed to log in", "failed to verify username", "401 unauthorized"}},
	{"glfw_error", "graphics_driver", []string{"glfw initialization", "failed to initialize glfw", "glfw error", "glfw"}},
	{"opengl_error", "graphics_driver", []string{"opengl error", "opengl 1282", "gl_invalid_operation", "failed to create opengl context", "org.lwjgl.openglexception"}},
	{"graphics_driver_error", "graphics_driver", []string{"display driver", "nvoglv", "atio", "amdgpu", "graphics driver", "pixel format"}},
	{"lwjgl_error", "graphics_driver", []string{"unsupported lwjgl", "lwjgl version", "lwjgl"}},
	{"openal_error", "audio", []string{"openal", "soft openal", "failed to initialize audio"}},
	{"sound_system_error", "audio", []string{"soundsystem", "sound engine", "paulscode"}},
	{"audio_device_error", "audio", []string{"audio device", "no audio", "mixer"}},
	{"jvm_invalid_option", "jvm_option", []string{"unrecognized vm option", "unrecognized option", "could not create the java virtual machine"}},
	{"jvm_create_failed", "java_install", []string{"could not create virtual machine", "error: could not open", "jvm.cfg", "failed to create the java virtual machine"}},
	{"java_32bit_heap", "memory", []string{"could not reserve enough space for", "requested object alignment", "32-bit"}},
	{"stack_overflow", "stack_overflow", []string{"stackoverflowerror"}},
	{"memory_native", "memory", []string{"native memory", "malloc failed", "out of memory: unable"}},
	{"heap_corrupt", "crash_report", []string{"corrupt heap", "gc failures", "fatal error has been detected"}},
	{"signal_crash", "crash_report", []string{"sigsegv", "signal 11", "fatal signal", "hs_err_pid"}},
	{"access_violation", "crash_report", []string{"exception_access_violation", "access violation", "0xc0000005", "exit code -1073741819"}},
	{"mixin_apply_failed", "mixin", []string{"mixin apply failed", "mixin transformation", "org.spongepowered.asm.mixin"}},
	{"mixin_conflict", "mixin", []string{"mixin config", "duplicate mixin", "mixin contains invalid"}},
	{"mod_missing_dependency", "mod_dep", []string{"requires mod", "missing mod", "moddependency", "depends on", "requires fabric-api", "missing or unsupported mandatory"}},
	{"mod_duplicate", "mod_duplicate", []string{"duplicate mods", "has already been registered", "two mods with the same"}},
	{"mod_corrupt", "mod_corrupt", []string{"invalid or corrupt jarfile", "error reading zip", "corrupt zip", "zip file closed"}},
	{"mod_version_mismatch", "mod_version", []string{"mod requires minecraft", "requires version", "not compatible with", "mod is for minecraft"}},
	{"fabric_loader_error", "loader", []string{"fabricloader", "net.fabricmc.loader.impl", "fabric loader"}},
	{"forge_loader_error", "loader", []string{"net.minecraftforge", "forge mod loader", "fmlearlydisplay"}},
	{"neoforge_loader_error", "loader", []string{"net.neoforged", "neoforge"}},
	{"mod_loader_crash", "loader", []string{"loader exception", "loader error", "fml", "mod loader"}},
	{"optifine_error", "optifine", []string{"optifine", "optifabric"}},
	{CauseNativeLibrary, "native_lib", []string{"unsatisfiedlinkerror", "failed to load native library", "could not load library", "exception_access_violation", "libgl"}},
	{"chunk_corrupt", "world", []string{"chunk data", "corrupt chunk", "chunk corruption"}},
	{"level_dat_corrupt", "world", []string{"level.dat is corrupt", "level.dat corrupted", "failed to read level.dat"}},
	{"missing_texture", "data_pack", []string{"missing texture", "unable to find texture", "texture not found"}},
	{"shader_error", "shader", []string{"shader pack", "shaders", "iris", "oculus", "shader"}},
	{"resource_pack_error", "data_pack", []string{"resource pack", "resourcepack"}},
	{"data_pack_error", "data_pack", []string{"datapack", "data pack"}},
	{"missing_asset", "file_missing", []string{"missing asset", "assets"}},
	{"server_connection", "network", []string{"connection refused", "failed to connect", "connectexception", "cannot connect", "server closed"}},
	{"server_timeout", "network", []string{"timed out", "timeoutexception", "readtimedout", "connect timed out"}},
	{"ssl_error", "ssl", []string{"sslhandshakeexception", "pkix", "certificate", "ssl"}},
	{"invalid_session", "auth", []string{"invalid session", "failed to verify username"}},
	{"auth_refresh_failed", "auth", []string{"failed to refresh access token", "refresh token", "refresh failed"}},
	{"authlib_error", "auth", []string{"authlib", "yggdrasil"}},
	{"permission_denied", "permission", []string{"accessdeniedexception", "permission denied", "eacces", "access is denied"}},
	{"disk_full", "disk_full", []string{"no space left on device", "not enough space", "disk full"}},
	{"file_not_found", "file_missing", []string{"filenotfoundexception", "no such file or directory", "cannot find the file"}},
	{"file_in_use", "permission", []string{"being used by another process", "file is busy", "file in use"}},
	{"antivirus_blocked", "permission", []string{"security software", "antivirus", "windows defender", "blocked by antivirus"}},
	{"missing_java", "java_install", []string{"java not found", "no java runtime", "could not find java", "java executable"}},
	{"java_path_invalid", "java_install", []string{"invalid java", "java path", "java is not"}},
	{"unsupported_java", "java_version", []string{"unsupported java", "requires java"}},
	{"os_unsupported", "java_install", []string{"unsupported os", "requires macos", "windows 7", "not supported on"}},
	{"process_launch_fail", "launcher_env", []string{"unable to launch", "failed to start", "could not launch", "error launching"}},
	{"prelaunch_failed", "launcher_env", []string{"pre-launch", "pre launch", "prelaunch", "启动前命令"}},
	{"port_in_use", "network", []string{"address already in use", "port is already", "bind exception"}},
	{"quick_play_fail", "network", []string{"quick play", "failed to join server"}},
	{"game_error_screen", "crash_report", []string{"exception was thrown, the game will display an error screen", "crash report saved to"}},
	{"logging_error", "crash_report", []string{"log4j", "log configuration"}},
	{"launcher_internal", "launcher_env", []string{"goroutine ", "panic: ", "runtime error"}},
	{CauseMissingLibrary, "class_path", []string{"noclassdeffounderror", "classnotfoundexception", "could not find or load main class", "nosuchmethoderror", "nosuchfielderror"}},
	{CauseCorruptWorld, "world", []string{"corrupt", "chunk file", "region file", "level.dat", "failed to load level", "exception reading"}},
	{"generic_fatal", "crash_report", []string{"fatal error", "uncaught exception", "unhandled exception"}},
}

// Causes 返回全部已知崩溃原因（用于 UI 文案完整性与测试）。
func Causes() []Cause {
	out := make([]Cause, 0, len(causeCatalog))
	for _, def := range causeCatalog {
		out = append(out, def.cause)
	}
	return out
}

// AdviceFor 返回原因对应的建议 ID；未知原因返回 "unknown"。
func AdviceFor(c Cause) string {
	for _, def := range causeCatalog {
		if def.cause == c {
			return def.advice
		}
	}
	return "unknown"
}

// Known 判断原因是否在目录中（unknown 不算已知原因）。
func Known(c Cause) bool {
	if c == "" || c == CauseUnknown {
		return false
	}
	for _, def := range causeCatalog {
		if def.cause == c {
			return true
		}
	}
	return false
}

const maxEvidence = 20

func matchCause(text string) (Cause, bool) {
	lower := strings.ToLower(text)
	for _, rule := range causeCatalog {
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
		bestPriority := len(causeCatalog)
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
	for i, rule := range causeCatalog {
		if rule.cause == c {
			return i
		}
	}
	return len(causeCatalog)
}

func lineText(ln Line) string {
	if ln.Raw != "" {
		return ln.Raw
	}
	return ln.Message
}
