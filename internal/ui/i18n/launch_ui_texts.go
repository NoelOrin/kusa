package i18n

var launchUiTexts = map[Key][2]string{
	HomeAccountTitle:   {"当前角色", "Current profile"},
	HomeAccountNone:    {"尚未添加账号", "No account added"},
	HomeAccountManage:  {"账号与皮肤", "Accounts & skins"},
	HomeLaunchStatus:   {"启动状态", "Launch status"},
	HomeStageStarting:  {"正在启动…", "Starting…"},
	HomeStageResolve:   {"解析实例与版本清单…", "Resolving instance…"},
	HomeStagePreflight: {"检查并补齐游戏文件…", "Checking game files…"},
	HomeStageJava:      {"选择 Java 运行环境…", "Selecting Java runtime…"},
	HomeStagePrelaunch: {"执行启动前命令…", "Running pre-launch commands…"},
	HomeStageLogSeen:   {"已出现日志输出", "Log output started"},
	HomeStageUserSet:   {"已设置游戏用户", "User set"},
	HomeStageLwjgl:     {"LWJGL 已确认", "LWJGL confirmed"},
	HomeStageOpenAL:    {"音频系统已加载", "Audio loaded"},
	HomeStageTextures:  {"材质已加载", "Textures loaded"},
	HomeStageIdle:      {"未在运行", "Not running"},
	HomeCancelLaunch:   {"取消启动", "Cancel launch"},
	HomeCustomHomepage: {"自定义主页", "Custom homepage"},
	HomeCustomEmpty:    {"自定义主页文件为空或无法读取", "Custom homepage file is empty or unreadable"},
	HomeCustomLoading:  {"正在加载自定义主页…", "Loading custom homepage…"},
	HomeAccountMethod:  {"验证方式", "Auth"},
}

func init() {
	for k, v := range launchUiTexts {
		catalogs[LangChinese][k] = v[0]
		catalogs[LangEnglish][k] = v[1]
	}
}
