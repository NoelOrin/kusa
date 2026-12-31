package ui

import (
	"context"
	"errors"
	"strings"

	"github.com/NoelOrin/kusa/internal/theme"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// errActionUnavailable 表示 app 尚未注入对应命令。
var errActionUnavailable = errors.New("ui: action unavailable")

// InstallRequest 是一次版本安装请求：在指定实例名下安装游戏版本与可选加载器。
type InstallRequest struct {
	// InstanceName 是安装完成后创建的实例名。
	InstanceName string
	// VersionID 是 Minecraft 游戏版本。
	VersionID string
	// Isolated 表示是否启用版本隔离。
	Isolated bool
	// LoaderID 是主加载器标识；空或 vanilla 表示原版或仅附加加载器。
	LoaderID string
	// LoaderVersion 是加载器版本；空表示默认版本。
	LoaderVersion string
	// OptiFineVersion 是叠加的 OptiFine 版本；空表示不安装。
	OptiFineVersion string
	// LiteLoaderVersion 是叠加的 LiteLoader 版本；空表示不安装。
	LiteLoaderVersion string
	// OptiFineRequiredForge / OptiFineRequiredNeoForge 是界面缓存的 OptiFine 兼容要求，
	// 仅用于实时提示，安装前由 app 以实际条目重新校验。
	OptiFineRequiredForge    string
	OptiFineRequiredNeoForge string
	// Addons 是所选附加组件（Fabric API / Legacy Fabric API / OptiFabric）。
	Addons []InstallAddonChoice
}

// InstallAddonChoice 是附加组件选择：FileID 为空且未禁用时自动选最新兼容版。
type InstallAddonChoice struct {
	Kind     string
	FileID   string
	Disabled bool
}

// InstallAddonFileView 是附加组件可选文件摘要。
type InstallAddonFileView struct {
	ID          string
	Name        string
	Version     string
	ReleaseType string
}

// PackageVersionView 是安装包页面的一行可下载版本或加载器安装器。
type PackageVersionView struct {
	Version     string
	ReleaseType string
}

// InstallCheckView 是安装配置的兼容性提示。
type InstallCheckView struct {
	// Conflict 非空表示组合不兼容，不能开始安装。
	Conflict string
	// Warnings 是结构化警告代码，由 UI 转成本地化文案。
	Warnings []string
}

// Commands 是由 app 注入的命令集合；UI 只经这些函数触发业务动作。
//
// 命令的具体实现与异步调度在 app 侧，UI 只负责调用并记录返回的错误。
type Commands struct {
	// Launch 启动指定实例。
	Launch func(ctx context.Context, instance string) error
	// InstallVersion 安装指定版本与加载器，成功后创建同名实例。
	InstallVersion func(ctx context.Context, req InstallRequest) error
	// CheckInstall 评估加载器组合的冲突与警告（纯规则，无网络）。
	CheckInstall func(req InstallRequest) InstallCheckView
	// ListInstallAddonFiles 返回附加组件指定游戏版本的可选文件。
	ListInstallAddonFiles func(ctx context.Context, kind, gameVersion string) ([]InstallAddonFileView, error)
	// InstanceRoot 返回实例根目录，用于安装页显示实例位置。
	InstanceRoot func() string
	// ListPackageVersions 返回安装包页面的版本列表；gameVersion 为空时返回与游戏版本无关的安装器列表。
	ListPackageVersions func(ctx context.Context, loaderID, gameVersion string) ([]PackageVersionView, error)
	// SaveMinecraftVersion 弹窗选择目录并另存版本清单与客户端核心 jar。
	SaveMinecraftVersion func(ctx context.Context, versionID string) error
	// SaveMinecraftServer 弹窗选择目录并另存版本清单与服务端 jar。
	SaveMinecraftServer func(ctx context.Context, versionID string) error
	// SaveLoaderPackage 弹窗选择保存位置并下载指定加载器安装器。
	SaveLoaderPackage func(ctx context.Context, loaderID, gameVersion, version string) error
	// ImportModpack 从本地整合包路径导入实例。
	ImportModpack func(ctx context.Context, path string) error
	// SearchComp 按条件检索资源项目。
	SearchComp func(ctx context.Context, q CompQuery) ([]CompProjectView, int, error)
	// ListVersions 返回游戏版本清单。
	ListVersions func(ctx context.Context) ([]VersionOptionView, error)
	// ListLoaderVersions 返回指定加载器与游戏版本的版本列表。
	ListLoaderVersions func(ctx context.Context, loaderID, gameVersion string) ([]LoaderVersionView, error)
	// CompFiles 返回资源项目的文件列表。
	CompFiles func(ctx context.Context, source, projectID string) ([]CompFileView, error)
	// CompProject 返回资源项目详情。
	CompProject func(ctx context.Context, source, projectID string) (CompProjectView, error)
	// SaveCompFile 弹窗选择位置并另存资源文件。
	SaveCompFile func(ctx context.Context, source, projectType, projectID, fileID string) error
	// CompFavorites 返回收藏的资源项目。
	CompFavorites func(ctx context.Context) ([]CompProjectView, error)
	// ToggleCompFavorite 添加或取消收藏。
	ToggleCompFavorite func(ctx context.Context, source, projectID, title, summary string, on bool) error
	// CompFavoriteGroups 返回收藏分组名（不含默认分组）。
	CompFavoriteGroups func(ctx context.Context) ([]string, error)
	// CreateCompFavoriteGroup 创建收藏分组。
	CreateCompFavoriteGroup func(ctx context.Context, name string) error
	// RenameCompFavoriteGroup 重命名收藏分组。
	RenameCompFavoriteGroup func(ctx context.Context, oldName, newName string) error
	// DeleteCompFavoriteGroup 删除收藏分组。
	DeleteCompFavoriteGroup func(ctx context.Context, name string) error
	// SetCompFavoriteGroup 移动收藏到分组。
	SetCompFavoriteGroup func(ctx context.Context, source, projectID, group string) error
	// CheckModUpdates 检查实例启用模组的可用更新。
	CheckModUpdates func(ctx context.Context, instance string) ([]ModUpdateView, error)
	// UpdateCompMod 下载并替换实例中的模组文件到指定新版本。
	UpdateCompMod func(ctx context.Context, instance, oldFileName, source, projectID, fileID string) error
	// InstallComp 下载资源项目文件（含必需依赖）到实例或导入整合包。
	InstallComp func(ctx context.Context, req CompInstallRequest) error
	// ListAccounts 返回账号列表与当前活跃账号 ID。
	ListAccounts func(ctx context.Context) ([]AccountView, string, error)
	// LoginAccount 登录账号并返回账号视图。
	LoginAccount func(ctx context.Context, method, username, password, server string) (AccountView, error)
	// SetActiveAccount 切换活跃账号。
	SetActiveAccount func(ctx context.Context, id string) error
	// LogoutAccount 注销并删除账号。
	LogoutAccount func(ctx context.Context, id string) error
	// GetAccountSkin 返回账号当前皮肤信息。
	GetAccountSkin func(ctx context.Context, id string) (AccountSkinView, error)
	// UploadAccountSkin 上传本地 PNG 皮肤（仅 Microsoft 账号支持）。
	UploadAccountSkin func(ctx context.Context, id, path, model string) error
	// GetInstanceMods 返回实例的 mod 列表。
	GetInstanceMods func(ctx context.Context, instance string) ([]ModView, error)
	// SetModEnabled 启用或禁用实例 mod。
	SetModEnabled func(ctx context.Context, instance, fileName string, enabled bool) error
	// ImportMod 从本地文件导入 mod 到实例。
	ImportMod func(ctx context.Context, instance, path string) error
	// DeleteMod 删除实例的 mod 文件。
	DeleteMod func(ctx context.Context, instance, fileName string) error
	// TrashMod 把实例的 mod 文件移到回收站；平台不支持时返回 platform.ErrUnsupported。
	TrashMod func(ctx context.Context, instance, fileName string) error
	// SaveInstance 更新实例设置。
	SaveInstance func(ctx context.Context, s InstanceSettingsView) error
	// RenameInstance 重命名实例。
	RenameInstance func(ctx context.Context, from, to string) error
	// DeleteInstance 删除实例。
	DeleteInstance func(ctx context.Context, name string) error
	// TrashInstance 把实例移到回收站。
	TrashInstance func(ctx context.Context, name string) error
	// ExportInstance 导出实例压缩包到目标路径。
	ExportInstance func(ctx context.Context, name, dest string) error
	// ExportModpack 把实例的 mods 与 config 导出为整合包 zip。
	ExportModpack func(ctx context.Context, name, dest string) error
	// ImportInstance 从实例压缩包导入实例，返回导入后的实例名。
	ImportInstance func(ctx context.Context, path string) (string, error)
	// CopyInstance 复制实例为另一个名称。
	CopyInstance func(ctx context.Context, from, to string) error
	// RefreshInstances 刷新实例列表快照，供后台导入完成后调用。
	RefreshInstances func(ctx context.Context) error
	// InstancesDirty 返回实例快照是否需要由 UI 线程重新拉取。
	InstancesDirty func() bool
	// CreateInstanceCategory 新建自定义实例分类。
	CreateInstanceCategory func(ctx context.Context, name string) error
	// RenameInstanceCategory 重命名自定义实例分类（实例归属保留）。
	RenameInstanceCategory func(ctx context.Context, from, to string) error
	// DeleteInstanceCategory 删除自定义实例分类（成员回到未分类）。
	DeleteInstanceCategory func(ctx context.Context, name string) error
	// SetInstanceCategory 设置实例所属分类名；空字符串表示移出分类。
	SetInstanceCategory func(ctx context.Context, instance, category string) error
	// ToggleInstanceFavorite 切换实例是否属于收藏夹。
	ToggleInstanceFavorite func(ctx context.Context, name string) error
	// SetInstanceHidden 设置实例是否隐藏。
	SetInstanceHidden func(ctx context.Context, name string, hidden bool) error
	// ListSaves 返回实例的存档列表。
	ListSaves func(ctx context.Context, instance string) ([]SaveView, error)
	// ImportSave 从目录或 zip 导入存档到实例。
	ImportSave func(ctx context.Context, instance, path string) error
	// DeleteSave 删除实例的指定存档。
	DeleteSave func(ctx context.Context, instance, id string) error
	// TrashSave 把实例的指定存档移到回收站。
	TrashSave func(ctx context.Context, instance, id string) error
	// ExportSave 把实例的指定存档导出为 zip。
	ExportSave func(ctx context.Context, instance, id, dest string) error
	// RenameSave 重命名存档。
	RenameSave func(ctx context.Context, instance, id, newName string) error
	// CopySave 复制存档。
	CopySave func(ctx context.Context, instance, id, newName string) error
	// ListInstancePacks 返回实例的资源包或光影包列表。
	ListInstancePacks func(ctx context.Context, instance, kind string) (PackListView, error)
	// ImportInstancePack 导入资源包或光影包。
	ImportInstancePack func(ctx context.Context, instance, kind, path string) error
	// ReinstallInstance 重装实例版本核心并把加载器更新到最新。
	ReinstallInstance func(ctx context.Context, instance string) error
	// ListInstanceScreenshots 列出实例 screenshots 目录下的截图。
	ListInstanceScreenshots func(ctx context.Context, instance string) (ScreenshotListView, error)
	// ReadInstanceScreenshot 读取实例截图 PNG 字节。
	ReadInstanceScreenshot func(ctx context.Context, instance, file string) ([]byte, error)
	// DeleteInstanceScreenshot 删除实例截图。
	DeleteInstanceScreenshot func(ctx context.Context, instance, file string) error
	// DeleteInstancePack 删除资源包或光影包。
	DeleteInstancePack func(ctx context.Context, instance, kind, name string) error
	// ListSaveDatapacks 返回存档的数据包列表。
	ListSaveDatapacks func(ctx context.Context, instance, id string) ([]SaveDatapackView, error)
	// ImportSaveDatapack 导入数据包到存档。
	ImportSaveDatapack func(ctx context.Context, instance, id, path string) error
	// DeleteSaveDatapack 删除存档的数据包。
	DeleteSaveDatapack func(ctx context.Context, instance, id, name string) error
	// ListJava 返回探测到的 Java 运行时。
	ListJava func(ctx context.Context) ([]JavaView, error)
	// InstallJava 下载并安装指定主版本的 Java，返回运行时。
	InstallJava func(ctx context.Context, major int) (JavaView, error)
	// AddJava 校验并登记手动添加的 Java 可执行文件。
	AddJava func(ctx context.Context, path string) (JavaView, error)
	// RemoveJava 删除托管的 Java 安装，或移除手动添加的 Java 条目。
	RemoveJava func(ctx context.Context, path string) error
	// SnapshotTasks 返回任务与速度快照（每帧读取，不发事件）。
	SnapshotTasks func() TaskSnapshotView
	// CleanProcesses 清理残留的游戏进程。
	CleanProcesses func(ctx context.Context) error
	// CancelTask 取消指定后台任务。
	CancelTask func(ctx context.Context, id int64) error
	// RetryTask 重试失败或已取消的后台任务。
	RetryTask func(ctx context.Context, id int64) error
	// ListSessions 返回运行中的游戏会话快照（每帧读取）。
	ListSessions func() []SessionView
	// CancelLaunch 结束指定实例的游戏会话进程。
	CancelLaunch func(ctx context.Context, instance string) error
	// KillLaunch 强制结束指定实例的游戏会话进程。
	KillLaunch func(ctx context.Context, instance string) error
	// ExportStack 导出指定实例运行中游戏的 Java 线程栈到目标路径。
	ExportStack func(ctx context.Context, instance, dest string) error
	// ExportCrashReport 将崩溃日志保存为单个文本文件并返回路径。
	ExportCrashReport func(ctx context.Context, req CrashReportRequest) (string, error)
	// CopyCrashReport 把完整崩溃日志写入剪贴板。
	CopyCrashReport func(ctx context.Context, req CrashReportRequest) error
	// ListCrashes 读取持久化的崩溃摘要（含早期未记录 Cause 的日志补全诊断）。
	ListCrashes func(ctx context.Context) ([]CrashView, error)
	// ExportSettings 导出当前启动器设置 JSON 到目标路径。
	ExportSettings func(ctx context.Context, dest string) error
	// ImportSettings 从 JSON 文件导入设置并应用。
	ImportSettings func(ctx context.Context, path string) error
	// ListFeedback 拉取仓库反馈（GitHub issues）列表。
	ListFeedback func(ctx context.Context) ([]FeedbackItemView, error)
	// GetAccountSkinImage 读取账号皮肤纹理 PNG 字节。
	GetAccountSkinImage func(ctx context.Context, id string) ([]byte, error)
	// ReadTextFile 读取文本文件内容（自定义主页等）。
	ReadTextFile func(ctx context.Context, path string) (string, error)
	// CreateInstance 新建实例。
	CreateInstance func(ctx context.Context, name, versionID string) error
	// SelectSavePath 弹出保存文件对话框并返回路径。
	SelectSavePath func(ctx context.Context, defaultName string) (string, error)
	// SaveSettings 保存设置。
	SaveSettings func(ctx context.Context, s SettingsView) error
	// SaveTheme 保存自定义主题到主题目录并切换生效。
	SaveTheme func(ctx context.Context, spec theme.Theme) error
	// DeleteTheme 删除自定义主题；若正在使用则恢复默认主题。
	DeleteTheme func(ctx context.Context, name string) error
	// SetThemeMode 切换当前主题的明暗模式并持久化（light / dark）。
	SetThemeMode func(ctx context.Context, mode string) error
	// ResetTheme 恢复默认主题。
	ResetTheme func(ctx context.Context) error
	// SelectFile 弹出文件选择并返回路径。
	SelectFile func(ctx context.Context) (string, error)
	// SelectPNGFile 弹出仅 PNG 过滤的文件选择并返回路径。
	SelectPNGFile func(ctx context.Context) (string, error)
	// SelectImageFile 弹出仅图片过滤的文件选择并返回路径。
	SelectImageFile func(ctx context.Context) (string, error)
	// OpenURL 用系统默认程序打开 http/https 链接。
	OpenURL func(ctx context.Context, url string) error
	// RevealPath 在系统文件管理器中定位路径。
	RevealPath func(ctx context.Context, path string) error
	// PingServer 测试指定 id 的服务器并返回最新状态。
	PingServer func(ctx context.Context, id int64, addr string) (ServerView, error)
	// AddServer 添加服务器。
	AddServer func(ctx context.Context, name, addr string) error
	// UpdateServer 修改服务器的名称与地址。
	UpdateServer func(ctx context.Context, id int64, name, addr string) error
	// DeleteServer 删除服务器。
	DeleteServer func(ctx context.Context, id int64) error
	// CopyServerAddr 把服务器地址复制到剪贴板。
	CopyServerAddr func(ctx context.Context, addr string) error
	// StartTunnel 加入指定网络的组网。
	StartTunnel func(ctx context.Context, network string) error
	// StopTunnel 停止当前组网并清理运行状态。
	StopTunnel func(ctx context.Context) error
	// TunnelStatus 返回当前组网运行状态与网络名。
	TunnelStatus func(ctx context.Context) (TunnelView, error)
	// SaveTunnelSettings 保存 EasyTier 组网设置（网络密钥、可执行文件路径）；空值保持原值。
	SaveTunnelSettings func(ctx context.Context, key, binary string) error
	// ExportLogs 导出日志到指定路径。
	ExportLogs func(ctx context.Context, path string) error
	// CheckUpdate 按指定渠道立即检查一次更新并返回结果。
	CheckUpdate func(ctx context.Context, channel string) (UpdateView, error)
	// ApplyUpdate 下载、校验并安装最近检查到的可用更新。
	ApplyUpdate func(ctx context.Context) error
	// FetchAnnouncement 拉取公告文本（带本地缓存）。
	FetchAnnouncement func(ctx context.Context) (string, error)
	// CopyText 把文本写入系统剪贴板。
	CopyText func(ctx context.Context, text string) error
}

// TunnelView 是组网运行态与配置的只读快照。
type TunnelView struct {
	Running bool
	Network string
	// KeySet 表示已保存 EasyTier 网络密钥。
	KeySet bool
	// Binary 是已保存的 easytier-core 路径；空表示从 PATH 查找。
	Binary string
}

// SessionView 是运行中游戏会话的只读快照。
type SessionView struct {
	// Instance 是实例名/会话标识。
	Instance string
	// PID 是游戏进程 PID。
	PID int
	// State 是会话状态（starting/running）。
	State string
	// StartedAt 是进程启动时间（Unix 毫秒）。
	StartedAt int64
}

// CrashReportRequest 是导出崩溃报告所需的一次崩溃快照。
type CrashReportRequest struct {
	// Instance 是实例名。
	Instance string
	// Reason 是原因摘要。
	Reason string
	// At 是崩溃时间（Unix 秒）。
	At int64
	// Cause 是原因分类 ID。
	Cause string
	// Evidence 是诊断命中的证据行。
	Evidence []string
	// LogPath 是会话日志路径。
	LogPath string
	// CrashReportPath 是游戏生成的崩溃报告路径；没有时为空。
	CrashReportPath string
}

// FeedbackItemView 是一条仓库反馈（issue）的只读摘要。
type FeedbackItemView struct {
	Number    int
	Title     string
	State     string
	URL       string
	Labels    []string
	UpdatedAt int64
}

// SettingsView 是配置的只读副本；UI 不 import config。
type SettingsView struct {
	// Language 是语言标识。
	Language string
	// ThemeName 是主题名。
	ThemeName string
	// FontFamily 是界面字体族；空表示内置字体。
	FontFamily string
	// DownloadSource 是下载源标识。
	DownloadSource string
	// DownloadMirrors 是按优先级排列的下载镜像 URL。
	DownloadMirrors []string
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
	MaxConcurrentDownloads int
	// MaxConnections 是最大连接数。
	MaxConnections int
	// SpeedLimitKBps 是限速 KB/s。
	SpeedLimitKBps int
	// MaxLogLines 是实时日志最大保留行数；0 表示不限制。
	MaxLogLines int
	// LogDebug 开启 Debug 级启动器日志。
	LogDebug bool
	// LogRetainDays 是日志保留天数；0 表示不限。
	LogRetainDays int
	// LogMaxSizeMB 是 logs/ 目录容量上限（MB）；0 表示不限。
	LogMaxSizeMB int
	// DisableCrashAnalysis 表示禁用自动崩溃分析。
	DisableCrashAnalysis bool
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
	HiddenPages              []string
	// —— 启动高级 ——
	MemoryInitialMB    int
	LockMemory         bool
	CustomInfo         string
	PreLaunchCommand   string
	PreLaunchWait      bool
	ProcessPriority    string
	IPStack            string
	LauncherVisibility string
	WindowTitle        string
	// DefaultMemoryMB 是全局默认最大堆内存；0 表示不添加 -Xmx。
	DefaultMemoryMB int
	// MemoryMode 是全局内存分配模式：auto 或 manual。
	MemoryMode string
	// ExtraJVM 是全局额外 JVM 参数（空格分隔展示）。
	ExtraJVM string
	// ExtraGame 是全局额外游戏参数（空格分隔展示）。
	ExtraGame string
	// WindowWidth 与 WindowHeight 是全局默认窗口尺寸；0 表示使用游戏默认。
	WindowWidth  int
	WindowHeight int
	// Fullscreen 表示全局默认全屏启动。
	Fullscreen bool
	// AutoJoinServer 是全局默认自动进入的服务器地址；空表示不自动进入。
	AutoJoinServer string
}

// invoke 执行一条命令：成功清空 LastError，失败写入 LastError。
//
// nil 命令或 errActionUnavailable 统一显示为「操作尚未接入」。
func (s *State) invoke(fn func(context.Context) error) bool {
	s.LastError = ""
	if fn == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return false
	}
	err := fn(context.Background())
	if errors.Is(err, errActionUnavailable) {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return false
	}
	if err != nil {
		s.LastError = err.Error()
		return false
	}
	return true
}

// launchSelected 启动当前选中的实例。
func (s *State) launchSelected() {
	s.launchInstance(s.SelectedInstance)
}

// launchInstance 启动指定实例；空实例名给出「找不到实例」提示。
func (s *State) launchInstance(name string) {
	if name == "" {
		s.LastError = s.tr(i18n.LaunchNotFound)
		return
	}
	s.spawn(func(ctx context.Context) error {
		if s.Commands.Launch == nil {
			return errActionUnavailable
		}
		return s.Commands.Launch(ctx, name)
	}, func(error) {
		// 启动准备结束（成功/失败/取消）后清掉准备阶段，后续阶段由会话事件重新写入。
		delete(s.LaunchStages, name)
	})
}

// installVersion 按安装向导草稿提交版本安装；提交后立即回到版本选择阶段。
func (s *State) installVersion() {
	req := s.installRequest()
	started := s.spawn(func(ctx context.Context) error {
		if s.Commands.InstallVersion == nil {
			return errActionUnavailable
		}
		return s.Commands.InstallVersion(ctx, req)
	}, func(err error) {
		if err != nil {
			return
		}
		s.refreshInstancesNow()
		if s.Settings.AutoSelectInstance && req.InstanceName != "" {
			s.SelectedInstance = req.InstanceName
		}
	})
	if started {
		s.downloadConfiguring = false
		s.Download = DownloadDraft{Isolated: true}
		s.installNameEdited = false
		s.installAutoName = ""
		s.installLoaderOpen = ""
		s.installAddonOpen = ""
		s.LoaderVersions = nil
		s.LoaderVersionsLoading = false
		s.LoaderVersionsErr = ""
		s.loaderVersionsFor = ""
		s.clearAddonFiles()
	}
}

// chooseModpackFile 选择整合包文件并写入草稿。
func (s *State) chooseModpackFile() {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectFile == nil {
			return errActionUnavailable
		}
		path, err := s.Commands.SelectFile(ctx)
		if err != nil {
			return err
		}
		s.Download.ModpackPath = path
		return nil
	})
}

// importModpack 导入草稿里的整合包。
func (s *State) importModpack() {
	path := s.Download.ModpackPath
	before := make(map[string]bool, len(s.Instances))
	for _, inst := range s.Instances {
		before[inst.Name] = true
	}
	s.spawn(func(ctx context.Context) error {
		if s.Commands.ImportModpack == nil {
			return errActionUnavailable
		}
		return s.Commands.ImportModpack(ctx, path)
	}, func(err error) {
		if err != nil {
			return
		}
		s.refreshInstancesNow()
		if !s.Settings.AutoSelectInstance {
			return
		}
		for _, inst := range s.Instances {
			if !before[inst.Name] {
				s.SelectedInstance = inst.Name
				break
			}
		}
	})
}

// createInstance 按实例页草稿新建实例，成功后清空草稿并选中新实例。
func (s *State) createInstance() {
	d := s.NewInstance
	s.invoke(func(ctx context.Context) error {
		if s.Commands.CreateInstance == nil {
			return errActionUnavailable
		}
		if err := s.Commands.CreateInstance(ctx, d.Name, d.VersionID); err != nil {
			return err
		}
		s.NewInstance = InstanceDraft{}
		s.SelectedInstance = d.Name
		return nil
	})
}

// chooseJavaPath 选择 Java 可执行文件并写入设置草稿。
func (s *State) chooseJavaPath() {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectFile == nil {
			return errActionUnavailable
		}
		path, err := s.Commands.SelectFile(ctx)
		if err != nil {
			return err
		}
		s.SettingsDraft.JavaPath = path
		return nil
	})
}

// saveSettings 把设置草稿保存为配置快照。
func (s *State) saveSettings() {
	v := s.SettingsDraft.View()
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SaveSettings == nil {
			return errActionUnavailable
		}
		if err := s.Commands.SaveSettings(ctx, v); err != nil {
			return err
		}
		s.Settings = v
		s.settingsSeen = v
		s.toast(NoticeSuccess, s.tr(i18n.NoticeSettingsSaved), "")
		return nil
	})
}

// reveal 在文件管理器中定位路径。
func (s *State) reveal(path string) {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.RevealPath == nil {
			return errActionUnavailable
		}
		return s.Commands.RevealPath(ctx, path)
	})
}

// openInstanceDir 打开选中实例的目录。
func (s *State) openInstanceDir() {
	inst, ok := s.selectedInstanceView()
	if !ok {
		return
	}
	s.reveal(inst.Dir)
}

// selectedInstanceView 返回当前选中的实例快照。
func (s *State) selectedInstanceView() (InstanceView, bool) {
	for _, v := range s.Instances {
		if v.Name == s.SelectedInstance {
			return v, true
		}
	}
	return InstanceView{}, false
}

// pingServer 测试服务器并把结果写回快照。
func (s *State) pingServer(id int64, addr string) {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.PingServer == nil {
			return errActionUnavailable
		}
		v, err := s.Commands.PingServer(ctx, id, addr)
		if err != nil {
			return err
		}
		s.applyServerPing(v)
		return nil
	})
}

// applyServerPing 把一次 Ping 结果合并进服务器列表。
//
// 优先按稳定 ID 匹配；缺少 ID 的旧结果回落到地址或名称匹配。
func (s *State) applyServerPing(v ServerView) {
	for i := range s.Servers {
		if (v.ID != 0 && s.Servers[i].ID == v.ID) ||
			(v.ID == 0 && (s.Servers[i].Addr == v.Addr || s.Servers[i].Name == v.Name)) {
			if s.Servers[i].Name != "" {
				v.Name = s.Servers[i].Name
			}
			if v.ID == 0 {
				v.ID = s.Servers[i].ID
			}
			s.Servers[i] = v
			return
		}
	}
	s.Servers = append(s.Servers, v)
}

// addServer 按工具页草稿添加服务器，成功后清空草稿。
func (s *State) addServer() {
	d := s.ServerDraft
	s.invoke(func(ctx context.Context) error {
		if s.Commands.AddServer == nil {
			return errActionUnavailable
		}
		if err := s.Commands.AddServer(ctx, d.Name, d.Addr); err != nil {
			return err
		}
		s.ServerDraft = ServerDraft{}
		return nil
	})
}

// startTunnel 加入草稿里的组网。
func (s *State) startTunnel() {
	network := s.TunnelNetwork
	s.invoke(func(ctx context.Context) error {
		if s.Commands.StartTunnel == nil {
			return errActionUnavailable
		}
		if err := s.Commands.StartTunnel(ctx, network); err != nil {
			return err
		}
		s.Tunnel.Running = true
		s.Tunnel.Network = network
		return nil
	})
}

// stopTunnel 停止当前组网并清理状态。
func (s *State) stopTunnel() {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.StopTunnel == nil {
			return errActionUnavailable
		}
		if err := s.Commands.StopTunnel(ctx); err != nil {
			return err
		}
		s.Tunnel.Running = false
		s.Tunnel.Network = ""
		return nil
	})
}

// saveTunnelSettings 保存组网密钥与 easytier-core 路径并刷新配置回显。
func (s *State) saveTunnelSettings() {
	key := strings.TrimSpace(s.TunnelKeyDraft)
	binary := strings.TrimSpace(s.TunnelBinaryDraft)
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SaveTunnelSettings == nil {
			return errActionUnavailable
		}
		if err := s.Commands.SaveTunnelSettings(ctx, key, binary); err != nil {
			return err
		}
		s.TunnelKeyDraft = ""
		s.TunnelBinaryDraft = ""
		return nil
	})
	s.refreshTunnel()
}

// refreshTunnel 从 app 读取组网运行态；用于页面进入时同步外部状态。
func (s *State) refreshTunnel() {
	if s.Commands.TunnelStatus == nil {
		return
	}
	s.spawn(func(ctx context.Context) error {
		v, err := s.Commands.TunnelStatus(ctx)
		if err == nil {
			s.Tunnel = v
		}
		return err
	}, nil)
}

// copyText 把文本写入剪贴板，成功后轻提示已复制。
func (s *State) copyText(text string) {
	ok := s.invoke(func(ctx context.Context) error {
		if s.Commands.CopyText == nil {
			return errActionUnavailable
		}
		return s.Commands.CopyText(ctx, text)
	})
	if ok {
		s.toast(NoticeSuccess, s.tr(i18n.NoticeCopied), "")
	}
}

// openURL 用系统浏览器打开链接；平台不支持时降级复制地址并给出警告。
func (s *State) openURL(url string) {
	s.LastError = ""
	if s.Commands.OpenURL == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	if err := s.Commands.OpenURL(context.Background(), url); err != nil {
		if s.Commands.CopyText != nil && s.Commands.CopyText(context.Background(), url) == nil {
			s.toast(NoticeWarning, s.tr(i18n.NoticeOpenUrlCopied), "")
			return
		}
		s.LastError = err.Error()
	}
}

// cleanProcesses 清理残留的游戏进程。
func (s *State) cleanProcesses() {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.CleanProcesses == nil {
			return errActionUnavailable
		}
		return s.Commands.CleanProcesses(ctx)
	})
}

// cancelTask 取消指定后台任务。
func (s *State) cancelTask(id int64) {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.CancelTask == nil {
			return errActionUnavailable
		}
		return s.Commands.CancelTask(ctx, id)
	})
}

// retryTask 重试指定后台任务；重试在新的后台协程中执行。
func (s *State) retryTask(id int64) {
	s.spawn(func(ctx context.Context) error {
		if s.Commands.RetryTask == nil {
			return errActionUnavailable
		}
		return s.Commands.RetryTask(ctx, id)
	}, nil)
}

// chooseLogExportPath 选择日志导出路径并写入草稿。
func (s *State) chooseLogExportPath() {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectFile == nil {
			return errActionUnavailable
		}
		path, err := s.Commands.SelectFile(ctx)
		if err != nil {
			return err
		}
		s.LogExportPath = path
		return nil
	})
}

// exportLogs 导出日志到草稿路径。
func (s *State) exportLogs() {
	path := s.LogExportPath
	s.invoke(func(ctx context.Context) error {
		if s.Commands.ExportLogs == nil {
			return errActionUnavailable
		}
		return s.Commands.ExportLogs(ctx, path)
	})
}
