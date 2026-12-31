package ui

import (
	"math"
	"reflect"
	"strings"
	"sync"

	"github.com/NoelOrin/kusa/internal/mc/memory"
)

// ProgressView 是下载或安装进度的只读快照。
type ProgressView struct {
	// Name 是任务名（文件名或版本 ID）。
	Name string
	// Step 是当前步骤或来源。
	Step string
	// Done 与 Total 是已完成量与总量。
	Done, Total int64
	// SpeedBPS 是字节每秒速度，仅下载有值。
	SpeedBPS float64
}

// MemoryInfoView 是系统物理内存快照（字节）。
type MemoryInfoView struct {
	TotalBytes     uint64
	AvailableBytes uint64
}

// Merge 用更新的进度快照覆盖指标，并保留已有的名称与步骤。
func (p *ProgressView) Merge(next ProgressView) {
	if next.Name != "" {
		p.Name = next.Name
	}
	if next.Step != "" {
		p.Step = next.Step
	}
	p.Done = next.Done
	p.Total = next.Total
	p.SpeedBPS = next.SpeedBPS
}

// Percent 返回 0 到 1 之间的完成比例；总量未知时为 0。
func (p ProgressView) Percent() float32 {
	if p.Total <= 0 {
		return 0
	}
	v := float32(p.Done) / float32(p.Total)
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// InstanceView 是实例列表的只读快照。
type InstanceView struct {
	// Name 是实例名。
	Name string
	// VersionID 是游戏版本。
	VersionID string
	// GameVersion 是实例所基于的 Minecraft 原版版本，用于资源兼容筛选与更新检查。
	GameVersion string
	// LoaderID 是实例版本清单推断出的加载器标识（fabric/forge/neoforge/quilt 等）；空表示原版。
	LoaderID string
	// Group 是实例所属自定义分类名；空表示未指定分类。
	Group string
	// Favorite 表示实例在收藏夹分组中。
	Favorite bool
	// Hidden 表示实例被隐藏，仅在隐藏分组模式下显示。
	Hidden bool
	// Running 表示该实例当前是否在运行。
	Running bool
	// Dir 是实例目录，用于「打开目录」。
	Dir string
	// ModsDir 是实例 mods 目录，用于导入 mod 与打开目录。
	ModsDir string
	// SavesDir 是实例存档目录。
	SavesDir string
	// Isolated 表示是否版本隔离。
	Isolated bool
	// MemoryMode 是实例内存方案：follow/auto/custom。
	MemoryMode string
	// MemoryMB 是实例自定义最大堆内存（MB）。
	MemoryMB int
	// ModCount 是实例已启用的 mod 文件数。
	ModCount int
	// ModKind 是自动内存档位：modded/optifine/vanilla。
	ModKind string
	// JavaPath 是实例手选 Java；空表示自动。
	JavaPath string
	// GPUPreference 是 GPU 偏好。
	GPUPreference string
	// ExtraJVM 是追加 JVM 参数（空格分隔展示）。
	ExtraJVM string
	// ExtraGame 是追加游戏参数（空格分隔展示）。
	ExtraGame string
	// WindowWidth 与 WindowHeight 是窗口尺寸；0 表示继承全局默认。
	WindowWidth  int
	WindowHeight int
	// Fullscreen 是全屏覆盖；空表示继承全局默认。
	Fullscreen string
	// AutoJoinServer 是启动后自动进入的服务器地址；空表示继承全局默认。
	AutoJoinServer string
	// MemoryInitialMB 是初始堆内存覆盖；0 表示继承全局默认。
	MemoryInitialMB int
	// LockMemory 是锁定内存覆盖（inherit/on/off）。
	LockMemory string
	// CustomInfo 是自定义信息（实例描述）；空表示继承全局默认。
	CustomInfo string
	// PreLaunchCommand 是启动前命令覆盖；空表示继承全局默认。
	PreLaunchCommand string
	// PreLaunchWait 是等待启动前命令覆盖（inherit/on/off）。
	PreLaunchWait string
	// ProcessPriority 是进程优先级覆盖；空表示继承全局默认。
	ProcessPriority string
	// IPStack 是 IP 协议偏好覆盖；空表示继承全局默认。
	IPStack string
	// WindowTitle 是游戏窗口标题覆盖；空表示继承全局默认。
	WindowTitle string
	// DisableCrashAnalysis 是禁用自动崩溃分析覆盖（inherit/on/off）。
	DisableCrashAnalysis string
}

// LogLine 是一行启动日志。
type LogLine struct {
	// Seq 是递增行号。
	Seq uint64
	// Instance 是产生日志的实例名。
	Instance string
	// Line 是脱敏后的日志文本。
	Line string
	// Level 是解析出的日志级别；空表示未知。
	Level string
}

// CrashView 是一条崩溃摘要。
type CrashView struct {
	// At 是崩溃发生的 Unix 秒时间戳。
	At int64
	// Instance 是崩溃实例名。
	Instance string
	// Reason 是崩溃原因摘要。
	Reason string
	// Cause 是 launch/analysis 的原因分类标识。
	Cause string
	// Evidence 是诊断命中的关键日志/崩溃报告行。
	Evidence []string
	// LogPath 是对应日志文件路径。
	LogPath string
	// CrashReportPath 是游戏生成的崩溃报告路径；没有时为空。
	CrashReportPath string
}

// ServerView 是一台服务器及其 Ping 结果。
type ServerView struct {
	// ID 是存储层分配的稳定主键，用于编辑、删除与 Ping 回填。
	ID int64
	// Name 是服务器显示名。
	Name string
	// Addr 是服务器地址。
	Addr string
	// MOTD 是服务器描述。
	MOTD string
	// Version 是服务器版本。
	Version string
	// Online 与 Max 是在线人数与上限。
	Online, Max int
	// LatencyMS 是延迟毫秒数。
	LatencyMS int64
	// Err 是 Ping 失败原因；为空表示最近一次 Ping 成功或尚未 Ping。
	Err string
}

// UpdateView 是可用更新的只读快照。
type UpdateView struct {
	// Available 表示是否存在新版本。
	Available bool
	// Version 是新版本号。
	Version string
	// URL 是下载地址。
	URL string
	// Notes 是更新说明。
	Notes string
	// PublishedAt 是发布时间（Unix 秒）。
	PublishedAt int64
}

// UpdateApplyView 是更新下载与安装流程的只读状态快照。
type UpdateApplyView struct {
	// Active 表示正在下载、校验或安装更新。
	Active bool
	// Stage 是当前阶段，取值见 event.UpdateStage* 常量。
	Stage string
	// Done 与 Total 是下载字节进度；Total 为 0 表示大小未知。
	Done, Total int64
	// SpeedBPS 是下载速度（字节/秒）。
	SpeedBPS float64
	// Ready 表示更新已就绪，等待用户手动重启。
	Ready bool
	// Err 是最近一次安装失败原因；为空表示没有失败。
	Err string
}

// LogRing 是带容量上限的日志缓冲；纯逻辑，可单测。
//
// 超出容量时丢弃最旧行；limit 为 0 表示不限制（保留全部行）。
type LogRing struct {
	mu    sync.Mutex
	limit int
	lines []LogLine
}

// NewLogRing 创建容量为 capacity 的环形缓冲；容量小于 1 时按 1 处理。
func NewLogRing(capacity int) *LogRing {
	if capacity < 1 {
		capacity = 1
	}
	return &LogRing{limit: capacity}
}

// Push 追加一行日志；缓冲满时覆盖最旧行。
func (r *LogRing) Push(line LogLine) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, line)
	r.trimLocked()
}

// Lines 按时间顺序返回全部日志的副本。
func (r *LogRing) Lines() []LogLine {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]LogLine(nil), r.lines...)
}

// Len 返回当前缓冲的行数。
func (r *LogRing) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.lines)
}

// Clear 清空缓冲中的全部日志行；容量与实例保持不变。
func (r *LogRing) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = nil
}

// Limit 返回当前容量上限；0 表示不限制。
func (r *LogRing) Limit() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.limit
}

// Resize 调整容量上限并裁剪超出部分；limit 为 0 表示不限制。
func (r *LogRing) Resize(limit int) {
	if limit < 0 {
		limit = 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.limit = limit
	r.trimLocked()
}

func (r *LogRing) trimLocked() {
	if r.limit > 0 && len(r.lines) > r.limit {
		r.lines = append([]LogLine(nil), r.lines[len(r.lines)-r.limit:]...)
	}
}

// SettingsDraft 是设置页的可编辑草稿；数值字段用浮点匹配输入控件。
type SettingsDraft struct {
	// Language 是语言标识。
	Language string
	// ThemeName 是主题名。
	ThemeName string
	// FontFamily 是界面字体族；空表示内置字体。
	FontFamily string
	// DownloadSource 是下载源标识。
	DownloadSource string
	// DownloadMirrors 是下载镜像列表草稿，按行或逗号分隔。
	DownloadMirrors string
	// AnnouncementURL 是公告文本地址。
	AnnouncementURL string
	// UpdateFeedURL 是稳定版更新清单地址。
	UpdateFeedURL string
	// UpdateDevFeedURL 是开发版更新清单地址。
	UpdateDevFeedURL string
	// UpdateChannel 是更新渠道：stable 或 dev。
	UpdateChannel string
	// UpdatePublicKey 是更新验签公钥。
	UpdatePublicKey string
	// MsAuthFlow 是正版（Microsoft）验证方式：authcode 或 devicecode。
	MsAuthFlow string
	// JavaPath 是 Java 可执行文件路径。
	JavaPath string
	// PreferMojang 表示优先使用 Mojang 源。
	PreferMojang bool
	// MaxConcurrentDownloads 是最大并发下载数。
	MaxConcurrentDownloads float64
	// MaxConnections 是最大连接数。
	MaxConnections float64
	// SpeedLimitKBps 是限速 KB/s。
	SpeedLimitKBps float64
	// MaxLogLines 是实时日志最大保留行数；0 表示不限制。
	MaxLogLines float64
	// LogDebug 开启 Debug 级启动器日志。
	LogDebug bool
	// LogRetainDays 是日志保留天数；0 表示不限。
	LogRetainDays float64
	// LogMaxSizeMB 是 logs/ 目录容量上限（MB）；0 表示不限。
	LogMaxSizeMB float64
	// DisableCrashAnalysis 表示禁用自动崩溃分析。
	DisableCrashAnalysis bool
	// DefaultMemoryMB 是全局默认最大堆内存。
	DefaultMemoryMB float64
	// MemoryMode 是全局内存分配模式。
	MemoryMode string
	// ExtraJVM 是全局额外 JVM 参数。
	ExtraJVM string
	// ExtraGame 是全局额外游戏参数。
	ExtraGame string
	// WindowWidth 与 WindowHeight 是全局默认窗口尺寸。
	WindowWidth  float64
	WindowHeight float64
	// Fullscreen 表示全局默认全屏启动。
	Fullscreen bool
	// AutoJoinServer 是全局默认自动进入的服务器地址；空表示不自动进入。
	AutoJoinServer string
	// —— 管理页 ——
	VersionSource      string
	HTTPProtocol       string
	AutoSelectInstance bool
	GameRoot           string
	AutoInstallDeps    bool
	ModManageStyle     string
	// —— 网络 ——
	ProxyMode        string
	ProxyURL         string
	ProxyUsername    string
	ProxyPassword    string
	ProxyHasPassword bool
	DoH              bool
	// —— 界面 ——
	LanguageAuto             bool
	RegionFormat             string
	ShowTrivia               bool
	LockWindowSize           bool
	HomepagePreset           string
	HomepageCustomPath       string
	HomepageShowContinue     bool
	HomepageShowRecent       bool
	HomepageShowAnnouncement bool
	HomepageShowUpdate       bool
	HomepageShowTips         bool
	HomepageShowLogs         bool
	HiddenPages              string
	// —— 启动高级 ——
	MemoryInitialMB    float64
	LockMemory         bool
	CustomInfo         string
	PreLaunchCommand   string
	PreLaunchWait      bool
	ProcessPriority    string
	IPStack            string
	LauncherVisibility string
	WindowTitle        string
}

// draftFromSettings 把配置快照转成可编辑草稿。
func draftFromSettings(v SettingsView) SettingsDraft {
	mode := v.MemoryMode
	if mode == "" {
		mode = memory.GlobalModeAuto
	}
	memMB := float64(v.DefaultMemoryMB)
	if memMB <= 0 {
		memMB = memory.FallbackMemoryMB
	}
	return SettingsDraft{
		Language:               v.Language,
		ThemeName:              v.ThemeName,
		FontFamily:             v.FontFamily,
		DownloadSource:         v.DownloadSource,
		DownloadMirrors:        strings.Join(v.DownloadMirrors, "\n"),
		AnnouncementURL:        v.AnnouncementURL,
		UpdateFeedURL:          v.UpdateFeedURL,
		UpdateDevFeedURL:       v.UpdateDevFeedURL,
		UpdateChannel:          v.UpdateChannel,
		UpdatePublicKey:        v.UpdatePublicKey,
		MsAuthFlow:             v.MsAuthFlow,
		JavaPath:               v.JavaPath,
		PreferMojang:           v.PreferMojang,
		MaxConcurrentDownloads: float64(v.MaxConcurrentDownloads),
		MaxConnections:         float64(v.MaxConnections),
		SpeedLimitKBps:         float64(v.SpeedLimitKBps),
		MaxLogLines:            float64(v.MaxLogLines),
		LogDebug:               v.LogDebug,
		LogRetainDays:          float64(v.LogRetainDays),
		LogMaxSizeMB:           float64(v.LogMaxSizeMB),
		DisableCrashAnalysis:   v.DisableCrashAnalysis,
		DefaultMemoryMB:        memMB,
		MemoryMode:             mode,
		ExtraJVM:               v.ExtraJVM,
		ExtraGame:              v.ExtraGame,
		WindowWidth:            float64(v.WindowWidth),
		WindowHeight:           float64(v.WindowHeight),
		Fullscreen:             v.Fullscreen,
		AutoJoinServer:         v.AutoJoinServer,
		VersionSource:          v.VersionSource, HTTPProtocol: v.HTTPProtocol,
		AutoSelectInstance: v.AutoSelectInstance, GameRoot: v.GameRoot, AutoInstallDeps: v.AutoInstallDeps,
		ModManageStyle: v.ModManageStyle,
		ProxyMode:      v.ProxyMode, ProxyURL: v.ProxyURL, ProxyUsername: v.ProxyUsername, ProxyHasPassword: v.ProxyHasPassword, DoH: v.DoH,
		LanguageAuto: v.LanguageAuto, RegionFormat: v.RegionFormat, ShowTrivia: v.ShowTrivia,
		LockWindowSize: v.LockWindowSize, HomepagePreset: v.HomepagePreset, HomepageCustomPath: v.HomepageCustomPath,
		HomepageShowContinue: v.HomepageShowContinue, HomepageShowRecent: v.HomepageShowRecent,
		HomepageShowAnnouncement: v.HomepageShowAnnouncement, HomepageShowUpdate: v.HomepageShowUpdate,
		HomepageShowTips: v.HomepageShowTips, HomepageShowLogs: v.HomepageShowLogs,
		HiddenPages:     strings.Join(v.HiddenPages, "\n"),
		MemoryInitialMB: float64(v.MemoryInitialMB), LockMemory: v.LockMemory, CustomInfo: v.CustomInfo,
		PreLaunchCommand: v.PreLaunchCommand, PreLaunchWait: v.PreLaunchWait, ProcessPriority: v.ProcessPriority,
		IPStack: v.IPStack, LauncherVisibility: v.LauncherVisibility,
		WindowTitle: v.WindowTitle,
	}
}

// View 把草稿转回配置快照，数值四舍五入取整。
func (d SettingsDraft) View() SettingsView {
	return SettingsView{
		Language:               d.Language,
		ThemeName:              d.ThemeName,
		FontFamily:             d.FontFamily,
		DownloadSource:         d.DownloadSource,
		DownloadMirrors:        splitSettingsList(d.DownloadMirrors),
		AnnouncementURL:        d.AnnouncementURL,
		UpdateFeedURL:          d.UpdateFeedURL,
		UpdateDevFeedURL:       d.UpdateDevFeedURL,
		UpdateChannel:          d.UpdateChannel,
		UpdatePublicKey:        d.UpdatePublicKey,
		MsAuthFlow:             d.MsAuthFlow,
		JavaPath:               d.JavaPath,
		PreferMojang:           d.PreferMojang,
		MaxConcurrentDownloads: int(math.Round(d.MaxConcurrentDownloads)),
		MaxConnections:         int(math.Round(d.MaxConnections)),
		SpeedLimitKBps:         int(math.Round(d.SpeedLimitKBps)),
		MaxLogLines:            int(math.Round(d.MaxLogLines)),
		LogDebug:               d.LogDebug,
		LogRetainDays:          int(math.Round(d.LogRetainDays)),
		LogMaxSizeMB:           int(math.Round(d.LogMaxSizeMB)),
		DisableCrashAnalysis:   d.DisableCrashAnalysis,
		DefaultMemoryMB:        int(math.Round(d.DefaultMemoryMB)),
		MemoryMode:             d.MemoryMode,
		ExtraJVM:               d.ExtraJVM,
		ExtraGame:              d.ExtraGame,
		WindowWidth:            int(math.Round(d.WindowWidth)),
		WindowHeight:           int(math.Round(d.WindowHeight)),
		Fullscreen:             d.Fullscreen,
		AutoJoinServer:         d.AutoJoinServer,
		VersionSource:          d.VersionSource, HTTPProtocol: d.HTTPProtocol,
		AutoSelectInstance: d.AutoSelectInstance, GameRoot: d.GameRoot, AutoInstallDeps: d.AutoInstallDeps,
		ModManageStyle: d.ModManageStyle,
		ProxyMode:      d.ProxyMode, ProxyURL: d.ProxyURL, ProxyUsername: d.ProxyUsername, ProxyPassword: d.ProxyPassword,
		ProxyHasPassword: d.ProxyHasPassword, DoH: d.DoH,
		LanguageAuto: d.LanguageAuto, RegionFormat: d.RegionFormat, ShowTrivia: d.ShowTrivia,
		LockWindowSize: d.LockWindowSize, HomepagePreset: d.HomepagePreset, HomepageCustomPath: d.HomepageCustomPath,
		HomepageShowContinue: d.HomepageShowContinue, HomepageShowRecent: d.HomepageShowRecent,
		HomepageShowAnnouncement: d.HomepageShowAnnouncement, HomepageShowUpdate: d.HomepageShowUpdate,
		HomepageShowTips: d.HomepageShowTips, HomepageShowLogs: d.HomepageShowLogs,
		HiddenPages:     splitSettingsList(d.HiddenPages),
		MemoryInitialMB: int(math.Round(d.MemoryInitialMB)), LockMemory: d.LockMemory, CustomInfo: d.CustomInfo,
		PreLaunchCommand: d.PreLaunchCommand, PreLaunchWait: d.PreLaunchWait, ProcessPriority: d.ProcessPriority,
		IPStack: d.IPStack, LauncherVisibility: d.LauncherVisibility,
		WindowTitle: d.WindowTitle,
	}
}

// splitSettingsList 解析按行或逗号分隔的列表输入，忽略空白项。
func splitSettingsList(raw string) []string {
	var out []string
	for _, item := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r'
	}) {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// settingsEqual 比较两个设置快照；切片字段需要值相等而不是比较底层指针。
func settingsEqual(a, b SettingsView) bool {
	return reflect.DeepEqual(a, b)
}

// CompQuery 是资源项目检索条件。
// CompInstallRequest 描述一次社区资源下载的目标与筛选上下文。
type CompInstallRequest struct {
	Source, ProjectType, ProjectID, FileID     string
	Instance, GameVersion, Loader, TargetWorld string
}

type CompQuery struct {
	Source      string
	ProjectType string
	Search      string
	GameVersion string
	Loader      string
	Categories  []string
	Sort        string
	Page        int
	PageSize    int
}

// VersionOptionView 是游戏版本下拉选项。
type VersionOptionView struct {
	ID          string
	Type        string
	URL         string
	ReleaseTime string
}

// LoaderVersionView 是加载器版本下拉选项。
type LoaderVersionView struct {
	Version     string
	ReleaseType string
	// RequiredForgeVersion / RequiredNeoForgeVersion 仅 OptiFine 条目使用，用于安装配置的兼容性提示。
	RequiredForgeVersion    string
	RequiredNeoForgeVersion string
}

// CompProjectView 是资源项目摘要。
type CompProjectView struct {
	Source string
	ID     string
	// ProjectType 是资源类型（mod / modpack / resourcepack / shader / datapack / world）。
	ProjectType string
	Slug        string
	Title       string
	Summary     string
	IconURL     string
	Categories  []string
	Downloads   int64
	UpdatedAt   int64
	Favorite    bool
	Group       string
}

// CompFileView 是资源项目文件摘要。
type CompFileView struct {
	Source       string
	ID           string
	Name         string
	Version      string
	ReleaseType  string
	GameVersions []string
	Loaders      []string
	Size         int64
	PublishedAt  int64
}

// ModUpdateView 是一个实例模组的更新检查结果。
type ModUpdateView struct {
	FileName         string
	Matched          bool
	Source           string
	ProjectID        string
	ProjectTitle     string
	InstalledVersion string
	LatestVersion    string
	LatestFileID     string
	HasUpdate        bool
}

// AccountView 是账号公开信息。
type AccountView struct {
	ID       string
	Method   string
	Username string
	UUID     string
	Server   string
}

// AccountDraft 是账号登录表单草稿。
type AccountDraft struct {
	Method   string
	Username string
	Password string
	Server   string
	// ServerPreset 是 Yggdrasil 验证服务器预设标识；空或 custom 表示自定义地址。
	ServerPreset string
}

// AccountDeviceCodeView 是 Microsoft 设备代码流等待用户授权时的提示。
type AccountDeviceCodeView struct {
	// UserCode 是用户在验证页输入的代码。
	UserCode string
	// VerificationURL 是用户打开并输入代码的验证地址。
	VerificationURL string
}

// AccountSkinView 是账号当前皮肤的只读信息。
type AccountSkinView struct {
	PlayerName string
	UUID       string
	TextureURL string
	// CapeURL 是账号当前披风纹理地址；无披风时为空。
	CapeURL string
	Model   string
}

// AccountSkinDraft 是皮肤上传表单草稿。
type AccountSkinDraft struct {
	Model string
}

// ModView 是实例 mod 摘要。
type ModView struct {
	FileName string
	Name     string
	Version  string
	ModID    string
	Enabled  bool
	// Err 非空表示该文件无法解析为 mod（损坏或不是合法 jar），此时 Name 为文件名。
	Err string
}

// InstanceSettingsView 是实例设置的可读快照。
type InstanceSettingsView struct {
	Name                 string
	VersionID            string
	Dir                  string
	Isolated             bool
	MemoryMode           string
	MemoryMB             int
	JavaPath             string
	GPUPreference        string
	ExtraJVM             string
	ExtraGame            string
	WindowWidth          int
	WindowHeight         int
	Fullscreen           string
	AutoJoinServer       string
	MemoryInitialMB      int
	LockMemory           string
	CustomInfo           string
	PreLaunchCommand     string
	PreLaunchWait        string
	ProcessPriority      string
	IPStack              string
	WindowTitle          string
	DisableCrashAnalysis string
}

// 实例全屏覆盖的取值：空表示继承全局默认。
const (
	FullscreenInherit = ""
	FullscreenOn      = "on"
	FullscreenOff     = "off"
)

// InstanceSettingsDraft 是实例设置的可编辑草稿。
type InstanceSettingsDraft struct {
	Name                 string
	VersionID            string
	Dir                  string
	ModsDir              string
	Isolated             bool
	MemoryMode           string
	MemoryMB             float64
	JavaPath             string
	GPUPreference        string
	ExtraJVM             string
	ExtraGame            string
	WindowWidth          float64
	WindowHeight         float64
	Fullscreen           string
	AutoJoinServer       string
	MemoryInitialMB      float64
	LockMemory           string
	CustomInfo           string
	PreLaunchCommand     string
	PreLaunchWait        string
	ProcessPriority      string
	IPStack              string
	WindowTitle          string
	DisableCrashAnalysis string
	NewName              string
	CopyName             string
}

// draftFromInstance 把实例快照转成设置草稿。
func draftFromInstance(v InstanceView) InstanceSettingsDraft {
	mode := v.MemoryMode
	mb := v.MemoryMB
	switch mode {
	case memory.InstanceFollow, memory.InstanceAuto, memory.InstanceCustom:
	default:
		if mb > 0 {
			mode = memory.InstanceCustom
		} else {
			mode = memory.InstanceFollow
		}
	}
	if mb <= 0 {
		mb = memory.FallbackMemoryMB
	}
	return InstanceSettingsDraft{
		Name: v.Name, VersionID: v.VersionID, Dir: v.Dir, ModsDir: v.ModsDir, Isolated: v.Isolated,
		MemoryMode: mode, MemoryMB: float64(mb), JavaPath: v.JavaPath, GPUPreference: v.GPUPreference,
		ExtraJVM: v.ExtraJVM, ExtraGame: v.ExtraGame,
		WindowWidth: float64(v.WindowWidth), WindowHeight: float64(v.WindowHeight), Fullscreen: v.Fullscreen,
		AutoJoinServer:  v.AutoJoinServer,
		MemoryInitialMB: float64(v.MemoryInitialMB), LockMemory: v.LockMemory, CustomInfo: v.CustomInfo,
		PreLaunchCommand: v.PreLaunchCommand, PreLaunchWait: v.PreLaunchWait,
		ProcessPriority: v.ProcessPriority, IPStack: v.IPStack, WindowTitle: v.WindowTitle,
		DisableCrashAnalysis: v.DisableCrashAnalysis,
		NewName:              v.Name,
	}
}

// View 把设置草稿转回可提交快照。
func (d InstanceSettingsDraft) View() InstanceSettingsView {
	return InstanceSettingsView{
		Name: d.Name, VersionID: d.VersionID, Dir: d.Dir, Isolated: d.Isolated,
		MemoryMode: d.MemoryMode, MemoryMB: int(d.MemoryMB + 0.5), JavaPath: d.JavaPath, GPUPreference: d.GPUPreference,
		ExtraJVM: d.ExtraJVM, ExtraGame: d.ExtraGame,
		WindowWidth: int(d.WindowWidth + 0.5), WindowHeight: int(d.WindowHeight + 0.5), Fullscreen: d.Fullscreen,
		AutoJoinServer:  d.AutoJoinServer,
		MemoryInitialMB: int(d.MemoryInitialMB + 0.5), LockMemory: d.LockMemory, CustomInfo: d.CustomInfo,
		PreLaunchCommand: d.PreLaunchCommand, PreLaunchWait: d.PreLaunchWait,
		ProcessPriority: d.ProcessPriority, IPStack: d.IPStack, WindowTitle: d.WindowTitle,
		DisableCrashAnalysis: d.DisableCrashAnalysis,
	}
}

// ScreenshotView 是实例截图摘要。
type ScreenshotView struct {
	// Name 是文件名。
	Name string
	// SizeBytes 是文件大小。
	SizeBytes int64
}

// ScreenshotListView 是实例截图目录的列表快照。
type ScreenshotListView struct {
	// Dir 是 screenshots 目录的绝对路径。
	Dir string
	// Shots 是截图列表（按文件名倒序）。
	Shots []ScreenshotView
}

// PackView 是资源包或光影包摘要。
type PackView struct {
	// Name 是文件名或目录名。
	Name string
	// IsDir 表示目录形态的资源。
	IsDir bool
	// SizeBytes 是文件大小（目录为 0）。
	SizeBytes int64
}

// PackListView 是某类资源目录（资源包/光影包）的列表快照。
type PackListView struct {
	// Dir 是资源目录的绝对路径。
	Dir string
	// Packs 是目录内的资源列表。
	Packs []PackView
}

// SaveDatapackView 是存档数据包摘要。
type SaveDatapackView struct {
	// Name 是数据包文件名或目录名。
	Name string
	// IsDir 表示目录形态的数据包。
	IsDir bool
	// SizeBytes 是文件大小（目录为 0）。
	SizeBytes int64
}

// SaveView 是存档摘要。
type SaveView struct {
	ID          string
	Name        string
	Dir         string
	VersionName string
	GameMode    string
	LastPlayed  int64
	SizeBytes   int64
}

// JavaView 是 Java 运行时摘要。
type JavaView struct {
	Path    string
	Version string
	Vendor  string
	Major   int
	Bits    int
	// Source 是运行时来源：managed（启动器下载安装）、manual（手动添加）、system（系统探测）。
	Source string
}

// Java 运行时来源标识。
const (
	JavaSourceManaged = "managed"
	JavaSourceManual  = "manual"
	JavaSourceSystem  = "system"
)

// TaskView 是一个后台任务摘要。
type TaskView struct {
	ID       int64
	Name     string
	Kind     string
	Step     string
	Status   string
	Done     int64
	Total    int64
	SpeedBPS float64
	Err      string
	// CanCancel 表示任务正在运行且支持取消。
	CanCancel bool
	// CanRetry 表示任务失败或已取消且支持重试。
	CanRetry bool
}

// TaskSnapshotView 是任务与下载速度快照。
type TaskSnapshotView struct {
	Tasks             []TaskView
	SpeedBPS          int64
	ActiveConnections int
	Active            int
}
