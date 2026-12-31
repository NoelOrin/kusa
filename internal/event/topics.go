package event

// 固定 topic 集合，与全局契约 §4 一致。payload 均为只读快照，UI 只订阅不回写。
const (
	// TopicDownloadProgress 由下载域发布。
	TopicDownloadProgress = "download.progress"
	// TopicInstallProgress 由安装域发布。
	TopicInstallProgress = "install.progress"
	// TopicLaunchOutput 由启动域发布，按 Seq 递增。
	TopicLaunchOutput = "launch.output"
	// TopicLaunchExit 由启动域发布，At 为 Unix 秒时间戳。
	TopicLaunchExit = "launch.exit"
	// TopicLaunchStage 由启动域发布，表示游戏日志监控阶段推进。
	TopicLaunchStage = "launch.stage"
	// TopicConfigChanged 由 app.SetConfig 在配置落盘后发布。
	TopicConfigChanged = "config.changed"
	// TopicUpdateAvailable 由 update.Checker 发现新版本时发布。
	TopicUpdateAvailable = "update.available"
	// TopicUpdateProgress 由 update.Checker 在应用更新时发布。
	TopicUpdateProgress = "update.progress"
	// TopicAccountDeviceCode 由 app 在 Microsoft 设备代码流等待授权时发布。
	TopicAccountDeviceCode = "account.deviceCode"
)

// 更新应用阶段标识，随 UpdateProgress.Stage 发布。
const (
	// UpdateStageDownloading 表示正在下载更新包。
	UpdateStageDownloading = "downloading"
	// UpdateStageVerifying 表示正在校验更新包摘要。
	UpdateStageVerifying = "verifying"
	// UpdateStageInstalling 表示正在启动更新安装器。
	UpdateStageInstalling = "installing"
)

// DownloadProgress 是一次下载进度的只读快照。
type DownloadProgress struct {
	Name     string
	Source   string
	Done     int64
	Total    int64
	SpeedBPS float64
}

// InstallProgress 是安装管线某一步的只读进度快照。
type InstallProgress struct {
	VersionID string
	Step      string
	Done      int
	Total     int
}

// LaunchOutput 是启动进程单行输出的只读快照。
type LaunchOutput struct {
	Instance string
	Line     string
	Seq      uint64
	// Level 是解析出的日志级别（INFO/WARN/ERROR/FATAL/DEBUG/TRACE）。
	Level string
}

// LaunchExit 是启动进程退出的只读快照。
type LaunchExit struct {
	Instance string
	Code     int
	Err      string
	At       int64
	// Cause 是 launch/analysis 的原因分类标识（如 out_of_memory）。
	Cause string
	// Evidence 是诊断匹配到的关键日志/崩溃报告行。
	Evidence []string
	// LogPath 是本次会话日志文件路径。
	LogPath string
	// CrashReportPath 是本次会话新增的游戏崩溃报告路径；没有时为空。
	CrashReportPath string
	// Cancelled 表示会话被用户取消，不是崩溃。
	Cancelled bool
}

// LaunchStage 是启动阶段推进的只读快照。
type LaunchStage struct {
	// Instance 是实例/会话标识。
	Instance string
	// Stage 是阶段标识：starting / log_seen / user_set / lwjgl / openal / textures。
	Stage string
}

// ConfigChanged 是配置变更后的只读快照；Theme 为 cfg.Theme.Name。
type ConfigChanged struct {
	Language       string
	Theme          string
	DownloadSource string
}

// UpdateAvailable 是发现可更新版本时的只读快照。
type UpdateAvailable struct {
	Version     string
	URL         string
	Notes       string
	PublishedAt int64
}

// UpdateProgress 是应用更新时的阶段与下载进度快照。
type UpdateProgress struct {
	Version  string
	Stage    string
	Done     int64
	Total    int64
	SpeedBPS float64
}

// AccountDeviceCode 是 Microsoft 设备代码流展示给用户的授权提示快照。
type AccountDeviceCode struct {
	// UserCode 是用户在验证页输入的代码。
	UserCode string
	// VerificationURL 是用户打开并输入代码的验证地址。
	VerificationURL string
}

// Envelope 供 UI 帧内消费，避免事件回调直接写界面状态。
type Envelope struct {
	Topic   string
	Payload any
}
