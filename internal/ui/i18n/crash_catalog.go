package i18n

// CrashCauseKey 返回崩溃原因标题的文案 key。
func CrashCauseKey(id string) Key { return Key("crash.cause-id." + id) }

// CrashAdviceKey 返回崩溃建议的文案 key。
func CrashAdviceKey(id string) Key { return Key("crash.advice-id." + id) }

// crashCauseTexts 是全部崩溃原因的中英文标题。
var crashCauseTexts = map[string][2]string{
	"out_of_memory":             {"内存不足", "Out of memory"},
	"unsupported_class_version": {"Java 版本过低", "Java version too old"},
	"mod_conflict":              {"模组冲突或依赖不完整", "Mod conflict or missing dependency"},
	"auth_expired":              {"登录凭据失效", "Authentication expired"},
	"glfw_error":                {"GLFW 初始化失败", "GLFW initialization failed"},
	"opengl_error":              {"OpenGL 错误", "OpenGL error"},
	"graphics_driver_error":     {"显卡驱动异常", "Graphics driver error"},
	"lwjgl_error":               {"LWJGL 异常", "LWJGL error"},
	"openal_error":              {"OpenAL 初始化失败", "OpenAL initialization failed"},
	"sound_system_error":        {"声音系统错误", "Sound system error"},
	"audio_device_error":        {"音频设备错误", "Audio device error"},
	"jvm_invalid_option":        {"JVM 参数无效", "Invalid JVM option"},
	"jvm_create_failed":         {"无法创建 Java 虚拟机", "Failed to create the JVM"},
	"java_32bit_heap":           {"32 位 Java 无法分配该内存", "32-bit Java cannot reserve that heap"},
	"stack_overflow":            {"栈溢出", "Stack overflow"},
	"memory_native":             {"本地内存不足", "Native memory exhausted"},
	"heap_corrupt":              {"堆内存损坏", "Corrupt heap"},
	"signal_crash":              {"进程收到致命信号", "Fatal signal"},
	"access_violation":          {"访问冲突", "Access violation"},
	"mixin_apply_failed":        {"Mixin 应用失败", "Mixin apply failed"},
	"mixin_conflict":            {"Mixin 冲突", "Mixin conflict"},
	"mod_missing_dependency":    {"模组缺少前置", "Missing mod dependency"},
	"mod_duplicate":             {"重复安装模组", "Duplicate mods"},
	"mod_corrupt":               {"模组文件损坏", "Corrupt mod file"},
	"mod_version_mismatch":      {"模组版本不匹配", "Mod version mismatch"},
	"fabric_loader_error":       {"Fabric 加载器错误", "Fabric loader error"},
	"forge_loader_error":        {"Forge 加载器错误", "Forge loader error"},
	"neoforge_loader_error":     {"NeoForge 加载器错误", "NeoForge loader error"},
	"mod_loader_crash":          {"模组加载器崩溃", "Mod loader crash"},
	"optifine_error":            {"OptiFine / OptiFabric 错误", "OptiFine / OptiFabric error"},
	"native_library":            {"native 库加载失败", "Native library failed to load"},
	"chunk_corrupt":             {"区块数据损坏", "Corrupt chunk data"},
	"level_dat_corrupt":         {"level.dat 损坏", "Corrupt level.dat"},
	"missing_texture":           {"缺失材质", "Missing texture"},
	"shader_error":              {"光影错误", "Shader error"},
	"resource_pack_error":       {"资源包错误", "Resource pack error"},
	"data_pack_error":           {"数据包错误", "Data pack error"},
	"missing_asset":             {"缺失游戏资源", "Missing game assets"},
	"server_connection":         {"服务器连接失败", "Server connection failed"},
	"server_timeout":            {"服务器连接超时", "Server connection timed out"},
	"ssl_error":                 {"SSL/TLS 错误", "SSL/TLS error"},
	"invalid_session":           {"会话无效", "Invalid session"},
	"auth_refresh_failed":       {"登录刷新失败", "Authentication refresh failed"},
	"authlib_error":             {"第三方验证错误", "Authlib error"},
	"permission_denied":         {"权限不足", "Permission denied"},
	"disk_full":                 {"磁盘空间不足", "Disk full"},
	"file_not_found":            {"文件不存在", "File not found"},
	"file_in_use":               {"文件被占用", "File in use"},
	"antivirus_blocked":         {"被安全软件拦截", "Blocked by security software"},
	"missing_java":              {"未找到 Java", "Java not found"},
	"java_path_invalid":         {"Java 路径无效", "Invalid Java path"},
	"unsupported_java":          {"Java 版本不受支持", "Unsupported Java version"},
	"os_unsupported":            {"系统版本不受支持", "Unsupported OS"},
	"process_launch_fail":       {"游戏进程启动失败", "Failed to start game process"},
	"prelaunch_failed":          {"启动前命令失败", "Pre-launch command failed"},
	"port_in_use":               {"端口被占用", "Port already in use"},
	"quick_play_fail":           {"快速进入服务器失败", "Quick Play failed"},
	"game_error_screen":         {"游戏显示错误界面", "Game error screen"},
	"logging_error":             {"日志系统错误", "Logging error"},
	"launcher_internal":         {"启动器内部错误", "Launcher internal error"},
	"missing_library":           {"缺少类或库", "Missing class or library"},
	"corrupt_world":             {"存档或区块损坏", "Corrupt world"},
	"generic_fatal":             {"未分类的致命错误", "Unclassified fatal error"},
}

// crashAdviceTexts 是全部崩溃建议的中英文文案。
var crashAdviceTexts = map[string][2]string{
	"memory":          {"调高内存分配或关闭占用内存的程序；检查 -Xmx 与 Java 位数是否合适。", "Increase allocated memory or close memory-hungry programs; check -Xmx and Java bitness."},
	"java_version":    {"使用与游戏版本匹配的 Java（例如 1.20.4 使用 Java 17）。", "Use the Java version matching the game (for example Java 17 for 1.20.4)."},
	"mod_conflict":    {"二分禁用模组定位冲突；换用匹配游戏与加载器版本的模组。", "Bisect mods to find the conflict; use mods matching game and loader versions."},
	"auth":            {"重新登录账号，检查系统时间与网络后重试。", "Sign in again and check system time and network."},
	"graphics_driver": {"更新显卡驱动，或尝试兼容的渲染器/启动参数。", "Update graphics drivers or try a compatible renderer/launch options."},
	"audio":           {"检查音频设备与驱动，尝试更换或禁用默认输出设备。", "Check audio devices and drivers; try another or disable the default output."},
	"jvm_option":      {"检查额外 JVM 参数拼写及当前 Java 是否支持。", "Check extra JVM options and whether the current Java supports them."},
	"java_install":    {"修复或重装 Java 运行时，并在设置中重新选择 Java 路径。", "Repair or reinstall the Java runtime and reselect the Java path in settings."},
	"stack_overflow":  {"检查递归调用或可疑模组，或适当增加 -Xss。", "Check recursion or suspicious mods, or increase -Xss moderately."},
	"crash_report":    {"查看完整崩溃报告与日志，优先处理最早出现的错误。", "Read the full crash report and logs, fix the first error."},
	"mixin":           {"更新或移除不兼容的 Mixin 模组，升级/重装加载器。", "Update or remove incompatible Mixin mods and reinstall/upgrade the loader."},
	"mod_dep":         {"安装缺失的前置模组，并确保版本匹配。", "Install missing dependency mods with matching versions."},
	"mod_duplicate":   {"删除重复或同一模组的多个版本文件。", "Remove duplicate files or multiple versions of the same mod."},
	"mod_corrupt":     {"重新下载损坏的模组文件，检查磁盘与下载源。", "Redownload the corrupt mod file and check disk/download source."},
	"mod_version":     {"换用与 Minecraft 和加载器版本匹配的模组。", "Use mod versions matching Minecraft and loader versions."},
	"loader":          {"重装或升级加载器，检查加载器安装文件是否完整。", "Reinstall or upgrade the loader and verify its files."},
	"optifine":        {"调整 OptiFine 与 Fabric/Forge 的兼容方式（如 OptiFabric），或移除 OptiFine。", "Adjust OptiFine compatibility (e.g. OptiFabric) or remove OptiFine."},
	"native_lib":      {"检查显卡驱动、系统架构与安全软件隔离，必要时重装 native 库。", "Check GPU drivers, architecture and AV quarantine; reinstall native libraries."},
	"world":           {"从备份恢复存档；可尝试删除受损区块或 level.dat。", "Restore from backup; try removing the damaged chunk or level.dat."},
	"data_pack":       {"移除或修复出错的数据包/资源包，确认版本匹配。", "Remove or fix the failing data pack/resource pack and match versions."},
	"shader":          {"禁用或更新光影包，检查显卡驱动与光影版本。", "Disable or update shader packs and check GPU drivers."},
	"file_missing":    {"重新安装缺失或损坏的游戏文件，检查路径。", "Reinstall missing/corrupt game files and check paths."},
	"network":         {"检查网络、服务器地址与防火墙，稍后重试。", "Check network, server address and firewall, then retry."},
	"ssl":             {"检查系统时间、代理与证书配置。", "Check system time, proxy and certificates."},
	"permission":      {"检查目录读写权限或安全软件拦截，避免受保护目录。", "Check directory permissions/AV blocking; avoid protected folders."},
	"disk_full":       {"清理磁盘空间或更改游戏目录。", "Free disk space or move the game directory."},
	"class_path":      {"重新安装版本或检查模组/库文件完整性。", "Reinstall the version or verify mod/library file integrity."},
	"launcher_env":    {"检查启动参数、目录、环境变量与启动前命令。", "Check launch options, directories, environment and pre-launch command."},
	"unknown":         {"查看日志与崩溃报告，尝试禁用模组或更换 Java。", "Check logs and crash report; try disabling mods or switching Java."},
}

func init() {
	for id, v := range crashCauseTexts {
		catalogs[LangChinese][CrashCauseKey(id)] = v[0]
		catalogs[LangEnglish][CrashCauseKey(id)] = v[1]
	}
	for id, v := range crashAdviceTexts {
		catalogs[LangChinese][CrashAdviceKey(id)] = v[0]
		catalogs[LangEnglish][CrashAdviceKey(id)] = v[1]
	}
}
