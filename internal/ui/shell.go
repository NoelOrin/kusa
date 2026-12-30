// Package ui 是 kusa 的表现层，基于 MyGo 的 GPU 绘制组件。
//
// 外壳为和风点阵卡片布局：纯白纸面铺疏朗点阵（18px 间距、1.7px 点径）、透明标题栏与
// 188px 左侧索引侧栏（启动页顶部是主题色启动卡）、右侧白色圆角卡片内容区。
// 导航状态、主题与页面选择都放在可单测的结构里，view 函数只负责把状态画出来；
// 业务动作一律经 app 注入的 Commands 触发，文案只来自 i18n，颜色来自 theme token
// （wordmark 的草字印标、墨色块除外）。
package ui

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/theme"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// Tab 是左侧主标签栏的标签，顺序与侧栏显示顺序一致。
type Tab int

// titleBarHeight 是纸面标题栏高度。
const titleBarHeight = 44

const (
	// titleBarPadLeft、titleBarPadRight 是标题栏左右内边距；顶层窗口控件与之对齐共用。
	titleBarPadLeft  = 18
	titleBarPadRight = 10
	// trafficLightsWidth 是 macOS 三枚信号灯占位宽度：3×12 + 2×8 间距 + 右侧 14 留白。
	trafficLightsWidth = 66
	// titleControlsWidth 是 Windows 三枚窗口按钮占位宽度：3×28 + 2×2 间距。
	titleControlsWidth = 88
)

// sidebarWidth 是索引侧栏宽度（含启动页顶部的浓缩启动区）。
const sidebarWidth = 188

// isDarwin 控制标题栏使用 macOS 信号灯还是 Windows 窗口按钮；测试可覆写。
var isDarwin = runtime.GOOS == "darwin"

const (
	// TabLaunch 是启动标签。
	TabLaunch Tab = iota
	// TabDownload 是下载标签。
	TabDownload
	// TabMultiplayer 是联机标签。
	TabMultiplayer
	// TabTools 是工具标签。
	TabTools
	// TabSetup 是设置标签。
	TabSetup
)

// Page 是主标签下的子页面与辅助页面。
type Page int

const (
	// 启动标签。
	// PageLaunch 是启动主页。
	PageLaunch Page = iota

	// 下载标签：Minecraft、社区资源、安装包三个分组。
	// PageDownloadInstall 是 Minecraft 游戏版本安装。
	PageDownloadInstall
	// PageDownloadMod 是模组下载。
	PageDownloadMod
	// PageDownloadModpack 是整合包下载与导入。
	PageDownloadModpack
	// PageDownloadDataPack 是数据包下载。
	PageDownloadDataPack
	// PageDownloadResourcePack 是资源包下载。
	PageDownloadResourcePack
	// PageDownloadShader 是光影包下载。
	PageDownloadShader
	// PageDownloadWorld 是世界下载。
	PageDownloadWorld
	// PageDownloadFavorites 是收藏夹。
	PageDownloadFavorites
	// PageDownloadClient 是 Minecraft 安装包。
	PageDownloadClient
	// PageDownloadOptiFine 是 OptiFine 安装。
	PageDownloadOptiFine
	// PageDownloadForge 是 Forge 安装。
	PageDownloadForge
	// PageDownloadNeoForge 是 NeoForge 安装。
	PageDownloadNeoForge
	// PageDownloadCleanroom 是 Cleanroom 安装。
	PageDownloadCleanroom
	// PageDownloadFabric 是 Fabric 安装。
	PageDownloadFabric
	// PageDownloadLegacyFabric 是 Legacy Fabric 安装。
	PageDownloadLegacyFabric
	// PageDownloadLabyMod 是 LabyMod 安装。
	PageDownloadLabyMod
	// PageDownloadLiteLoader 是 LiteLoader 安装。
	PageDownloadLiteLoader

	// 设置标签：游戏、工具、启动器、关于四个分组。
	// PageSetupLaunch 是启动设置。
	PageSetupLaunch
	// PageSetupJava 是 Java 设置。
	PageSetupJava
	// PageSetupGameManage 是游戏管理设置。
	PageSetupGameManage
	// PageSetupUI 是个性化设置。
	PageSetupUI
	// PageSetupLanguage 是语言设置。
	PageSetupLanguage
	// PageSetupMisc 是杂项设置。
	PageSetupMisc
	// PageSetupAbout 是软件信息。
	PageSetupAbout
	// PageSetupUpdate 是软件更新。
	PageSetupUpdate
	// PageSetupFeedback 是反馈。
	PageSetupFeedback
	// PageSetupLog 是查看日志。
	PageSetupLog

	// 联机标签。
	// PageMultiplayer 是联机大厅：组网与服务器列表。
	PageMultiplayer

	// 工具标签。
	// PageToolsTest 是百宝箱。
	PageToolsTest

	// 辅助页面（标题栏显示返回按钮）。
	// PageInstances 是实例选择。
	PageInstances
	// PageLogs 是实时日志。
	PageLogs
	// PageCrash 是崩溃分析。
	PageCrash
	// PageHelp 是帮助。
	PageHelp
	// PageAccounts 是账号管理。
	PageAccounts
	// PageInstanceSettings 是实例设置。
	PageInstanceSettings
	// PageSaves 是存档管理。
	PageSaves
	// PageTasks 是任务与速度。
	PageTasks
)

// pageInfo 描述一个页面的位置与抬头副标题。
type pageInfo struct {
	page    Page
	tab     Tab
	group   i18n.Key
	label   i18n.Key
	tagline i18n.Key
}

// pageCatalog 是主标签子页的顺序与分组唯一来源。
var pageCatalog = []pageInfo{
	{PageLaunch, TabLaunch, "", i18n.TabLaunch, i18n.TaglineLaunch},

	{PageDownloadInstall, TabDownload, "", i18n.NavDownloadMinecraft, i18n.TaglineDownloadInstall},
	{PageDownloadMod, TabDownload, i18n.GroupCommunity, i18n.NavDownloadMod, i18n.TaglineDownloadMod},
	{PageDownloadModpack, TabDownload, i18n.GroupCommunity, i18n.NavDownloadModpack, i18n.TaglineDownloadModpack},
	{PageDownloadDataPack, TabDownload, i18n.GroupCommunity, i18n.NavDownloadDataPack, i18n.TaglineDownloadDataPack},
	{PageDownloadResourcePack, TabDownload, i18n.GroupCommunity, i18n.NavDownloadResourcePack, i18n.TaglineDownloadResourcePack},
	{PageDownloadShader, TabDownload, i18n.GroupCommunity, i18n.NavDownloadShader, i18n.TaglineDownloadShader},
	{PageDownloadWorld, TabDownload, i18n.GroupCommunity, i18n.NavDownloadWorld, i18n.TaglineDownloadWorld},
	{PageDownloadFavorites, TabDownload, i18n.GroupCommunity, i18n.NavDownloadFavorites, i18n.TaglineDownloadFavorites},

	{PageDownloadClient, TabDownload, i18n.GroupInstallation, i18n.NavDownloadClient, i18n.TaglineDownloadClient},
	{PageDownloadOptiFine, TabDownload, i18n.GroupInstallation, i18n.NavDownloadOptiFine, i18n.TaglineDownloadOptiFine},
	{PageDownloadForge, TabDownload, i18n.GroupInstallation, i18n.NavDownloadForge, i18n.TaglineDownloadForge},
	{PageDownloadNeoForge, TabDownload, i18n.GroupInstallation, i18n.NavDownloadNeoForge, i18n.TaglineDownloadNeoForge},
	{PageDownloadCleanroom, TabDownload, i18n.GroupInstallation, i18n.NavDownloadCleanroom, i18n.TaglineDownloadCleanroom},
	{PageDownloadFabric, TabDownload, i18n.GroupInstallation, i18n.NavDownloadFabric, i18n.TaglineDownloadFabric},
	{PageDownloadLegacyFabric, TabDownload, i18n.GroupInstallation, i18n.NavDownloadLegacyFabric, i18n.TaglineDownloadLegacyFabric},
	{PageDownloadLabyMod, TabDownload, i18n.GroupInstallation, i18n.NavDownloadLabyMod, i18n.TaglineDownloadLabyMod},
	{PageDownloadLiteLoader, TabDownload, i18n.GroupInstallation, i18n.NavDownloadLiteLoader, i18n.TaglineDownloadLiteLoader},

	{PageSetupLaunch, TabSetup, i18n.GroupGame, i18n.NavSetupLaunch, i18n.TaglineSetupLaunch},
	{PageSetupJava, TabSetup, i18n.GroupGame, i18n.NavSetupJava, i18n.TaglineSetupJava},
	{PageSetupGameManage, TabSetup, i18n.GroupGame, i18n.NavSetupGameManage, i18n.TaglineSetupGameManage},
	{PageSetupUI, TabSetup, i18n.GroupLauncher, i18n.NavSetupUI, i18n.TaglineSetupUI},
	{PageSetupLanguage, TabSetup, i18n.GroupLauncher, i18n.NavSetupLanguage, i18n.TaglineSetupLanguage},
	{PageSetupMisc, TabSetup, i18n.GroupLauncher, i18n.NavSetupMisc, i18n.TaglineSetupMisc},
	{PageSetupAbout, TabSetup, i18n.GroupAbout, i18n.NavSetupAbout, i18n.TaglineSetupAbout},
	{PageSetupUpdate, TabSetup, i18n.GroupAbout, i18n.NavSetupUpdate, i18n.TaglineSetupUpdate},
	{PageSetupFeedback, TabSetup, i18n.GroupAbout, i18n.NavSetupFeedback, i18n.TaglineSetupFeedback},
	{PageSetupLog, TabSetup, i18n.GroupAbout, i18n.NavSetupLog, i18n.TaglineSetupLog},

	{PageMultiplayer, TabMultiplayer, "", i18n.NavToolsLobby, i18n.TaglineMultiplayer},
	{PageToolsTest, TabTools, "", i18n.NavToolsTest, i18n.TaglineToolsTest},
}

// auxCatalog 是辅助页面的顺序与文案唯一来源。
var auxCatalog = []pageInfo{
	{PageInstances, -1, "", i18n.NavInstances, i18n.TaglineInstances},
	{PageLogs, -1, "", i18n.NavLogs, i18n.TaglineLogs},
	{PageCrash, -1, "", i18n.NavCrash, i18n.TaglineCrash},
	{PageHelp, -1, "", i18n.NavHelp, i18n.TaglineHelp},
	{PageAccounts, -1, "", i18n.NavAccounts, i18n.TaglineAccounts},
	{PageInstanceSettings, -1, "", i18n.NavInstanceSettings, i18n.TaglineInstanceSettings},
	{PageSaves, -1, "", i18n.NavSaves, i18n.TaglineSaves},
	{PageTasks, -1, "", i18n.NavTasks, i18n.TaglineTasks},
}

// tabCatalog 是侧栏标签的顺序与文案唯一来源。
var tabCatalog = []struct {
	tab Tab
	key i18n.Key
}{
	{TabLaunch, i18n.TabLaunch},
	{TabDownload, i18n.TabDownload},
	{TabMultiplayer, i18n.TabMultiplayer},
	{TabTools, i18n.TabTools},
	{TabSetup, i18n.TabSetup},
}

// State 是外壳的界面状态。
type State struct {
	// Page 是当前选中的页。
	Page Page
	// Tr 是文案翻译器。
	Tr i18n.Translator
	// Theme 是主题管理器，可为 nil（使用 MyGo 默认主题）。
	Theme *theme.Manager
	// Themes 是可切换的主题表，由 app 注入；config.changed 按名切换。
	Themes map[string]theme.Theme
	// Commands 是 app 注入的命令集合。
	Commands Commands
	// Version 是启动器版本号（由 cli.Version 注入）。
	Version string
	// Region 是日期时间格式化使用的区域设置。
	Region string

	// 只读快照，由 Subscribe/drainEvents 在 UI 帧更新。
	// AccountName 是当前账号显示名。
	AccountName string
	// Downloads 是当前下载进度。
	Downloads ProgressView
	// Installs 是当前安装进度。
	Installs ProgressView
	// Instances 是实例列表。
	Instances []InstanceView
	// RecentLog 是最近若干行启动日志。
	RecentLog []LogLine
	// Crashes 是崩溃摘要列表。
	Crashes []CrashView
	// Servers 是服务器列表与最近 Ping 结果。
	Servers []ServerView
	// Settings 是当前配置快照。
	Settings SettingsView
	// LastError 是最近一次操作或事件处理的错误。
	LastError string
	// Update 是可用更新快照。
	Update UpdateView
	// UpdateChecking 表示正在手动检查更新。
	UpdateChecking bool
	// UpdateChecked 表示已完成至少一次手动检查。
	UpdateChecked bool
	// UpdateCheckErr 是最近一次手动检查的错误。
	UpdateCheckErr string
	// UpdateApply 是更新下载与安装状态。
	UpdateApply UpdateApplyView
	// Announcement 是拉取到的公告文本；为空时显示静态文案。
	Announcement string

	// 页面草稿与选择状态。
	// Download 是下载页的表单草稿。
	Download DownloadDraft
	// NewInstance 是实例页的新建草稿。
	NewInstance InstanceDraft
	// SelectedInstance 是当前选中的实例名。
	SelectedInstance string
	// ServerDraft 是工具页的添加服务器草稿。
	ServerDraft ServerDraft
	// ServerEditID 是正在编辑的服务器 id；0 表示未在编辑。
	ServerEditID int64
	// ServerEditDraft 是服务器编辑草稿。
	ServerEditDraft ServerDraft
	// TunnelNetwork 是工具页的组网网络名。
	TunnelNetwork string
	// Tunnel 是组网运行态快照。
	Tunnel TunnelView
	// RoomCode 是联机房间号草稿。
	RoomCode string
	// LogFilter 是日志页的过滤关键字。
	LogFilter string
	// LogPaused 表示日志页暂停跟随新日志；日志仍写入环形缓冲。
	LogPaused bool
	// pausedLogs 是暂停跟随时冻结的展示快照。
	pausedLogs []LogLine
	// LogExportPath 是日志导出路径草稿。
	LogExportPath string
	// LogLevels 是启用的日志级别过滤集合；空集合表示显示全部级别。
	LogLevels map[string]bool
	// LogMaxLines 是日志缓冲的最大行数；0 表示不限制。
	LogMaxLines int
	// LogMaxDraft 是日志页最大行数输入草稿。
	LogMaxDraft float64
	// logMaxSeen 记录上次同步到草稿的最大行数。
	logMaxSeen int
	// Sessions 是运行中的游戏会话快照。
	Sessions []SessionView
	// LaunchStages 是各会话最近上报的启动阶段。
	LaunchStages map[string]string
	// Feedback 是拉取到的仓库反馈列表。
	Feedback        []FeedbackItemView
	feedbackLoaded  bool
	feedbackLoading bool
	feedbackTried   bool
	feedbackErr     string
	// 启动页账号皮肤预览状态。
	skinImageFor     string
	skinImageLoading bool
	skinImageErr     string
	skinBitmap       *ui.Bitmap
	// 自定义主页内容缓存。
	homepageCustom        string
	homepageCustomFor     string
	homepageCustomLoading bool
	homepageCustomErr     string
	// 启动器窗口可见性状态。
	hadSessions    bool
	hiddenByLaunch bool
	// revealHidden 表示 F12 临时显示被隐藏的页面。
	revealHidden bool
	// drops 是窗口文件拖放到 UI 帧的投递通道。
	drops chan []string
	// SettingsDraft 是设置页的可编辑草稿。
	SettingsDraft SettingsDraft
	// SystemMemory 是系统物理内存快照，供内存分配预览使用。
	SystemMemory MemoryInfoView
	// ThemeEditor 是自定义主题编辑器的可编辑草稿。
	ThemeEditor ThemeEditorDraft
	// themeEditorReady 表示编辑器草稿已按当前主题初始化。
	themeEditorReady bool

	// 资源项目检索与收藏状态。
	CompSearch           string
	CompResultsPage      Page
	CompSource           string
	CompVersion          string
	CompLoader           string
	CompTag              string
	CompSort             string
	CompPage             int
	CompResultPage       int
	CompResults          []CompProjectView
	CompTotal            int
	CompSearching        bool
	CompFiles            []CompFileView
	CompFilesProject     string
	CompFilesSource      string
	CompFilesLoading     bool
	CompFavorites        []CompProjectView
	compFavoritesLoaded  bool
	compFavoritesLoading bool
	// 社区资源详情页状态：来源、项目、加载状态与文件筛选。
	CompDetailSource        string
	CompDetailID            string
	CompDetail              CompProjectView
	CompDetailLoading       bool
	CompDetailErr           string
	CompDetailVersionFilter string
	CompDetailLoaderFilter  string
	// 收藏分组状态。
	CompFavoriteGroups       []string
	CompFavoriteGroup        string
	compFavoriteGroupsLoaded bool
	CompFavoriteDraft        string
	CompFavoriteMoveTargets  []string
	CompFavoriteRenameDraft  string
	// 实例模组更新检查状态。
	ModUpdates        []ModUpdateView
	modUpdatesFor     string
	modUpdatesLoading bool
	modUpdatesErr     string

	// 版本与加载器版本下拉状态。
	MinecraftVersions     []VersionOptionView
	VersionsLoading       bool
	VersionsErr           string
	versionsLoaded        bool
	LoaderVersions        []LoaderVersionView
	LoaderVersionsLoading bool
	LoaderVersionsErr     string
	loaderVersionsFor     string
	// 下载页安装向导状态：版本选择后进入配置阶段，否则展示版本分类列表。
	downloadConfiguring bool
	// installNameEdited 表示用户改过实例名；false 时随加载器选择自动更新默认名。
	installNameEdited bool
	// installAutoName 是最近一次自动生成的实例名。
	installAutoName string
	// installOpenCategory 是版本列表当前展开的分类；空表示均折叠。
	installOpenCategory string
	// installLoaderOpen 是安装向导中当前展开的加载器卡片标识。
	installLoaderOpen string
	// installAddonOpen 是安装向导中当前展开的附加组件卡片标识。
	installAddonOpen string
	// addonFiles / addonFilesKey 缓存当前展开附加组件的可选文件列表。
	addonFiles        []InstallAddonFileView
	addonFilesKey     string
	addonFilesLoading bool
	addonFilesErr     string
	// 安装包页面状态：当前加载器、展开的游戏版本、分页与版本列表。
	packageLoaderFor       string
	packageOpenGame        string
	packageGamePage        int
	packageVersions        []PackageVersionView
	packageVersionsKey     string
	packageVersionsLoading bool
	packageVersionsErr     string

	// 账号状态。
	Accounts        []AccountView
	ActiveAccountID string
	accountsLoaded  bool
	accountsLoading bool
	AccountDraft    AccountDraft
	// AccountSkin 是最近查看的账号皮肤信息。
	AccountSkin         AccountSkinView
	skinFor             string
	skinLoading         bool
	skinUploading       bool
	AccountSkinDraft    AccountSkinDraft
	announcementLoaded  bool
	announcementLoading bool

	// 实例设置、mod 与存档状态。
	InstanceSettingsDraft InstanceSettingsDraft
	instanceSettingsSeen  InstanceView
	InstanceMods          []ModView
	instanceModsFor       string
	instanceModsLoading   bool
	Saves                 []SaveView
	savesFor              string
	savesLoaded           bool
	savesLoading          bool

	// 服务器自动 Ping 状态：记录进行中与已发起（按 id 对应地址）的请求。
	serverPinging map[int64]bool
	serverPinged  map[int64]string

	// Java 与任务状态。
	JavaRuntimes      []JavaView
	javaLoaded        bool
	javaLoading       bool
	JavaDownloadMajor int
	Tasks             TaskSnapshotView

	// tabPages 记录每个主标签上次停留的子页。
	tabPages [TabSetup + 1]Page
	// stack 是辅助页面的返回栈。
	stack []Page
	// win 是主窗口，用于标题栏的最小化与关闭。
	win *mygo.Window
	// events 是事件总线到 UI 帧的投递通道。
	events chan event.Envelope
	// results 是异步命令结果回到 UI 帧的通道。
	results chan asyncResult
	// logs 是启动输出的环形缓冲。
	logs *LogRing
	// settingsSeen 记录上次同步到草稿的配置快照。
	settingsSeen SettingsView
	// tabHover 是上一帧悬停的一级标签下标；-1 表示没有悬停。
	tabHover int
	// themeRun 在主题主色或明暗模式变化时递增，驱动主题切换的满窗色块过渡。
	themeRun   uint64
	lastAccent ui.Color
	// lastDark 记录上一帧的明暗模式；暗色切换即使主色不变也要触发主题过渡。
	lastDark bool
	// fromAccent 记录切换前的主色，让色块从旧主色渐变到新主色。
	fromAccent ui.Color
	// themeFlashActive 表示满窗色块过渡仍在播放；播完即停止构建覆盖层，下一轮重新开始。
	themeFlashActive bool
	// confirm 是当前打开的确认弹窗。
	confirm *ConfirmDialog
	// confirmOpen 与 confirm 同步，供弹窗组件关闭时使用。
	confirmOpen bool
}

// NewState 返回默认界面状态。
func NewState(lang string) *State {
	return &State{
		Page:              PageLaunch,
		Tr:                i18n.New(lang),
		AccountName:       "Player",
		tabPages:          [5]Page{PageLaunch, PageDownloadInstall, PageMultiplayer, PageToolsTest, PageSetupLaunch},
		events:            make(chan event.Envelope, eventBuffer),
		results:           make(chan asyncResult, 64),
		drops:             make(chan []string, 8),
		logs:              NewLogRing(1000),
		LogLevels:         map[string]bool{},
		LogMaxLines:       1000,
		LogMaxDraft:       1000,
		logMaxSeen:        1000,
		LaunchStages:      map[string]string{},
		SettingsDraft:     SettingsDraft{Language: lang},
		CompSource:        "modrinth",
		AccountDraft:      AccountDraft{Method: "offline"},
		JavaDownloadMajor: 17,
		Download:          DownloadDraft{Isolated: true},
		tabHover:          -1,
	}
}

// lookupPage 返回页面的目录信息。
func lookupPage(p Page) (pageInfo, bool) {
	for _, info := range pageCatalog {
		if info.page == p {
			return info, true
		}
	}
	for _, info := range auxCatalog {
		if info.page == p {
			return info, true
		}
	}
	return pageInfo{}, false
}

// Select 切换到指定页面并返回是否发生变化。
//
// 主标签子页会清空返回栈并记住该标签停留的子页；辅助页会压入返回栈。
// 未知页面不改变任何状态。
func (s *State) Select(p Page) bool {
	info, ok := lookupPage(p)
	if !ok {
		return false
	}
	if p == PageMultiplayer && s.Page != p {
		s.serverPinged = nil
	}
	if p == PageInstances && s.Page != p {
		s.versionsLoaded = false
	}
	if info.tab >= 0 {
		if s.Page == p && len(s.stack) == 0 {
			return false
		}
		s.tabPages[info.tab] = p
		s.stack = nil
		s.Page = p
		if p == PageMultiplayer {
			s.refreshTunnel()
		}
		return true
	}
	if s.Page == p {
		return false
	}
	if len(s.stack) == 0 || s.stack[len(s.stack)-1] != s.Page {
		s.stack = append(s.stack, s.Page)
	}
	s.Page = p
	return true
}

// SelectTab 切换到主标签并恢复它上次停留的子页。
func (s *State) SelectTab(tab Tab) bool {
	if tab < TabLaunch || tab > TabSetup {
		return false
	}
	target := s.tabPages[tab]
	if s.Page == target && len(s.stack) == 0 {
		return false
	}
	if target == PageMultiplayer && s.Page != target {
		s.serverPinged = nil
	}
	s.Page = target
	s.stack = nil
	if target == PageMultiplayer {
		s.refreshTunnel()
	}
	return true
}

// Back 返回上一个页面；没有返回栈时返回 false。
func (s *State) Back() bool {
	if len(s.stack) == 0 {
		return false
	}
	s.Page = s.stack[len(s.stack)-1]
	s.stack = s.stack[:len(s.stack)-1]
	return true
}

// CanBack 表示当前是否处于辅助页（标题栏应显示返回按钮）。
func (s *State) CanBack() bool {
	return len(s.stack) > 0
}

// TabOfPage 返回页面所属的主标签；辅助页返回 false。
func TabOfPage(p Page) (Tab, bool) {
	info, ok := lookupPage(p)
	if !ok || info.tab < 0 {
		return 0, false
	}
	return info.tab, true
}

// currentTab 返回当前页所属的主标签；辅助页回落到启动标签。
func (s *State) currentTab() Tab {
	if tab, ok := TabOfPage(s.Page); ok {
		return tab
	}
	return TabLaunch
}

// railTab 返回左侧主导航应高亮的主标签；打开辅助页时沿用来源页的主标签。
func (s *State) railTab() Tab {
	if tab, ok := TabOfPage(s.Page); ok {
		return tab
	}
	for i := len(s.stack) - 1; i >= 0; i-- {
		if tab, ok := TabOfPage(s.stack[i]); ok {
			return tab
		}
	}
	return TabLaunch
}

// LabelKey 返回页面在导航里使用的文案 key；未知页面返回空。
func LabelKey(p Page) i18n.Key {
	info, ok := lookupPage(p)
	if !ok {
		return ""
	}
	return info.label
}

// Pages 返回全部主标签子页，顺序与目录一致。
func Pages() []Page {
	out := make([]Page, 0, len(pageCatalog))
	for _, info := range pageCatalog {
		out = append(out, info.page)
	}
	return out
}

// AllPages 返回全部主标签子页与辅助页。
func AllPages() []Page {
	out := Pages()
	for _, info := range auxCatalog {
		out = append(out, info.page)
	}
	return out
}

// TabPages 返回某个主标签下的子页。
func TabPages(tab Tab) []Page {
	var out []Page
	for _, info := range pageCatalog {
		if info.tab == tab {
			out = append(out, info.page)
		}
	}
	return out
}

// Tabs 返回全部主标签，顺序与侧栏一致。
func Tabs() []Tab {
	out := make([]Tab, 0, len(tabCatalog))
	for _, item := range tabCatalog {
		out = append(out, item.tab)
	}
	return out
}

// navGroup 是左侧子页导航的一个分组。
type navGroup struct {
	key   i18n.Key
	pages []Page
}

// navGroups 返回指定主标签的子页分组，保持目录顺序。
func navGroups(tab Tab) []navGroup {
	var out []navGroup
	for _, info := range pageCatalog {
		if info.tab != tab {
			continue
		}
		if len(out) == 0 || out[len(out)-1].key != info.group {
			out = append(out, navGroup{key: info.group})
		}
		out[len(out)-1].pages = append(out[len(out)-1].pages, info.page)
	}
	return out
}

// View 是窗口的根视图，MyGo 每帧调用它。
func (s *State) View(c *ui.Context) {
	s.drainEvents()
	s.refreshLiveState()
	s.applyTheme(c)
	s.registerShortcuts(c)
	tk := lobetheme.TokensOf(c)
	s.beatTheme(tk)

	root := ui.Column(c).Fill().Background(tk.BgBase).
		Draw(func(p *ui.Painter, r ui.Rect) {
			drawPaperDots(p, r, tk)
			drawPaperWatermark(p, r, tk)
		})
	root.Children(func() {
		s.viewTitleBar(c)
		ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
			s.viewSidebar(c)
			ui.Column(c).Grow(1).Basis(0).Children(func() {
				s.pageBody(c)
			})
		})
		if s.Tasks.Active > 0 {
			s.floatingTasksButton(c)
		}
		if s.themeRun > 0 {
			s.themeFlash(c)
		}
		s.windowControls(c)
		s.viewConfirm(c)
	})
}

// applyTheme 在当前帧应用主题。
func (s *State) applyTheme(c *ui.Context) {
	if s.Theme != nil {
		s.Theme.Apply(c)
	}
}

// beatTheme 在主题主色或明暗模式变化时递增计数，让主题切换（含暗色切换）播放满窗色块过渡。
func (s *State) beatTheme(tk *lobetheme.Tokens) {
	if s.lastAccent == (ui.Color{}) {
		s.lastAccent = tk.Primary
		s.fromAccent = tk.Primary
		s.lastDark = tk.Dark
		return
	}
	if s.lastAccent != tk.Primary || s.lastDark != tk.Dark {
		s.fromAccent = s.lastAccent
		s.lastAccent = tk.Primary
		s.lastDark = tk.Dark
		s.themeRun++
		s.themeFlashActive = true
	}
}

// pageKey 是页面内容容器的稳定标识：换页时让旧页出场、新页入场。
type pageKey struct{ page Page }

// themeFlashKey 是主题过渡关键帧的键：按运行编号区分，避免下一次切换从上一次的进度 1 继续。
type themeFlashKey uint64

// tabLabelKey 返回主标签的文案 key。
func tabLabelKey(tab Tab) i18n.Key {
	for _, item := range tabCatalog {
		if item.tab == tab {
			return item.key
		}
	}
	return i18n.TabLaunch
}

// titleText 返回标题栏中显示的路径：主标签 / 子页（英文大写与等宽呈现）。
func (s *State) titleText() string {
	tab := s.railTab()
	tabKey := tabLabelKey(tab)
	parts := []string{s.tr(tabKey)}
	if pageKey := LabelKey(s.Page); pageKey != "" && pageKey != tabKey {
		parts = append(parts, s.tr(pageKey))
	}
	return strings.ToUpper(strings.Join(parts, " / "))
}

// viewTitleBar 绘制纸面标题栏：左侧草字印标与 wordmark，中间路径，右侧窗口控件；
// 打开辅助页时改为返回按钮 + 页面标题。
func (s *State) viewTitleBar(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	darwin := isDarwin

	ui.Row(c).FillWidth().Height(titleBarHeight).DragWindow().
		Padding(0, titleBarPadRight, 0, titleBarPadLeft).Gap(11).AlignItems(ui.Center).Children(func() {
		if s.CanBack() {
			ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Children(func() {
				if darwin {
					ui.Box(c).Width(trafficLightsWidth)
				}
				btn := uiTitleButton(c, lucide.ArrowLeft(), 28)
				if btn.Clicked() {
					s.Back()
				}
				ui.Text(c, s.tr(LabelKey(s.Page))).FontSize(14).FontWeight(600).
					LetterSpacing(.5).TextColor(tk.Text).SingleLine()
			})
			ui.Row(c).Grow(1).Basis(0).Justify(ui.End).AlignItems(ui.Center).Children(func() {
				if !darwin {
					ui.Box(c).Width(titleControlsWidth)
				}
			})
			return
		}

		// 左：macOS 信号灯占位与 kusa wordmark；信号灯由 windowControls 画在最上层。
		ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Children(func() {
			if darwin {
				ui.Box(c).Width(trafficLightsWidth)
			} else {
				ui.Box(c).Width(14)
			}
			ui.Row(c).AlignItems(ui.Center).Gap(6).Translate(0, -1.5).Children(func() {
				brandSeal(c, 22)
				brandWordmark(c, 2, tk.Text)
			})
		})

		// 中：主标签 / 子页路径。
		ui.Row(c).Grow(1).Basis(0).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Background(tk.FillSecondary).Radius(999).Padding(5, 10, 5, 10).
				Key(s.titleText()).Transition(motion.Crumb).Children(func() {
				ui.Text(c, s.titleText()).FontSize(7.5).LetterSpacing(2.2).Font(monoFont).
					TextColor(tk.TextTertiary).SingleLine()
			})
		})

		// 右：Windows 控件占位；按钮由 windowControls 画在最上层。
		ui.Row(c).Grow(1).Basis(0).Justify(ui.End).AlignItems(ui.Center).Children(func() {
			if !darwin {
				ui.Box(c).Width(titleControlsWidth)
			}
		})
	})
}

// windowControls 把窗口控件画在根视图最上层：主题切换色块铺在控件下方，
// macOS 信号灯与 Windows 最小化/最大化/关闭始终可见、可点。
func (s *State) windowControls(c *ui.Context) {
	if isDarwin {
		ui.Row(c).Absolute().Left(titleBarPadLeft).Top((titleBarHeight - 12) / 2).ZIndex(10).Children(func() {
			s.macTrafficLights(c)
		})
		return
	}
	ui.Row(c).Absolute().Right(titleBarPadRight).Top((titleBarHeight - 28) / 2).ZIndex(10).Children(func() {
		s.titleControls(c)
	})
}

// macTrafficLights 在 macOS 上自绘红/黄/绿交通灯（关闭/最小化/缩放），悬停显示符号。
func (s *State) macTrafficLights(c *ui.Context) {
	ui.Row(c).Gap(8).Padding(0, 14, 0, 0).AlignItems(ui.Center).Children(func() {
		s.macLight(c, ui.Hex("#ff5f57"), "×", func() {
			if s.win != nil {
				s.win.Close()
			}
		})
		s.macLight(c, ui.Hex("#febc2e"), "−", func() {
			if s.win != nil {
				s.win.Minimize()
			}
		})
		s.macLight(c, ui.Hex("#28c840"), "+", func() {
			if s.win != nil {
				s.win.ToggleMaximize()
			}
		})
	})
}

// macLight 绘制一枚 12px 交通灯按钮。
func (s *State) macLight(c *ui.Context, color ui.Color, glyph string, action func()) {
	b := ui.ButtonBase(c).Row().Size(12, 12).Radius(6).AlignItems(ui.Center).Justify(ui.Center).
		Background(color).Cursor(ui.CursorPointer)
	b.Children(func() {
		if b.Hovered() {
			ui.Text(c, glyph).FontSize(10).FontWeight(700).LineHeight(12).TextColor(ui.RGBA(0, 0, 0, 0.6))
		}
	})
	if b.Clicked() && action != nil {
		action()
	}
}

// titleControls 绘制 Windows 风格的最小化/最大化/关闭按钮。
func (s *State) titleControls(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	mk := func(icon *ui.SVG, close bool, action func()) {
		b := ui.ButtonBase(c).Row().Size(28, 28).Radius(999).AlignItems(ui.Center).Justify(ui.Center).
			Cursor(ui.CursorPointer).Transition(motion.Fade)
		iconColor := tk.TextSecondary
		switch {
		case close && b.Hovered():
			b = b.Background(ui.Hex("#e81123"))
			iconColor = ui.Hex("#ffffff")
		case b.Hovered():
			b = b.Background(tk.FillSecondary)
			iconColor = tk.Text
		}
		b.Children(func() {
			ui.Icon(c, icon).FontSize(12).TextColor(iconColor)
		})
		if b.Clicked() && action != nil {
			action()
		}
		motion.Pressable(b)
	}
	ui.Row(c).AlignItems(ui.Center).Gap(2).Children(func() {
		mk(lucide.Minus(), false, func() {
			if s.win != nil {
				s.win.Minimize()
			}
		})
		maxIcon := lucide.Square()
		if s.win != nil && s.win.IsMaximized() {
			maxIcon = lucide.Copy()
		}
		mk(maxIcon, false, func() {
			if s.win != nil {
				s.win.ToggleMaximize()
			}
		})
		mk(lucide.X(), true, func() {
			if s.win != nil {
				s.win.Close()
			}
		})
	})
}

// viewSidebar 绘制左侧索引侧栏：顶部是常驻的主题色启动卡，其下是编号主标签与子页目录。
func (s *State) viewSidebar(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	ui.Column(c).Width(sidebarWidth).Background(tint(tk.Primary, 0.04)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y, W: 1, H: r.H}, tint(tk.Primary, 0.16), 0)
		}).Children(func() {
		s.sidebarLaunch(c)
		layout.ScrollArea(c, layout.ScrollAreaProps{}, func() {
			ui.Column(c).FillWidth().Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(10, 18, 6, 18).Children(func() {
					ui.Box(c).Size(4, 4).Radius(2).Background(tk.Primary).Shrink(0)
					ui.Text(c, strings.ToUpper(s.tr(i18n.SidebarContents))).FontSize(7.5).LetterSpacing(2.4).
						Font(monoFont).TextColor(tk.TextTertiary).SingleLine()
				})
				s.sidebarTabs(c)
				s.sidebarSubpages(c)
			})
		}).Grow(1).Basis(0)
		s.sidebarFooter(c)
	})
}

// tabHeightKey 是一级标签行高动画的稳定键。
type tabHeightKey int

// 一级标签行的目标高度：常规 33、有二级菜单时未选中收缩到 25、悬停放大到 40。
const (
	tabHeight       = float32(33)
	tabShrunkHeight = float32(25)
	tabHoverHeight  = float32(40)
)

// tabHeightTarget 返回一级标签行的目标高度：出现二级菜单时未选中项收缩；悬停项放大。
func tabHeightTarget(hasSubpages, active, hovered bool) float32 {
	switch {
	case hovered:
		return tabHoverHeight
	case hasSubpages && !active:
		return tabShrunkHeight
	default:
		return tabHeight
	}
}

// tabHasSubpages 判断主标签是否有二级菜单。
func tabHasSubpages(tab Tab) bool { return len(navGroups(tab)) > 0 }

// sidebarTabs 绘制主标签导航。出现二级菜单时，未选中的一级标签收缩而选中项保持高度；
// 悬停的一级标签用弹簧放大；墨色胶囊按各行动画后的高度追踪选中项的位置与高度。
func (s *State) sidebarTabs(c *ui.Context) {
	active := 0
	for i, item := range tabCatalog {
		if item.tab == s.railTab() {
			active = i
			break
		}
	}
	tk := lobetheme.TokensOf(c)
	sub := tabHasSubpages(s.railTab())
	ui.Column(c).FillWidth().Padding(0, 10, 0, 10).Children(func() {
		tabs := ui.Column(c).FillWidth()
		heights := make([]float32, len(tabCatalog))
		for i := range tabCatalog {
			target := tabHeightTarget(sub, i == active, i == s.tabHover)
			heights[i] = tabs.AnimateTo(tabHeightKey(i), target, motion.TabSpring)
		}
		pillTop := float32(0)
		for i := 0; i < active; i++ {
			pillTop += heights[i]
		}
		pillH := heights[active]
		tabs = tabs.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X, Y: r.Y + pillTop, W: r.W, H: pillH}, tk.Primary, min(10, pillH/2))
		})
		hover := -1
		tabs.Children(func() {
			for i, item := range tabCatalog {
				if s.sidebarTabRow(c, item.tab, item.key, i, heights[i]) {
					hover = i
				}
			}
		})
		if hover != s.tabHover {
			s.tabHover = hover
			c.Invalidate()
		}
	})
}

// sidebarTabRow 绘制 01–05 编号主标签行；当前标签用主题底色文字，背景由滑动胶囊绘制。
// 返回该行当前是否被悬停，供父级决定下一帧的放大目标。
func (s *State) sidebarTabRow(c *ui.Context, tab Tab, label i18n.Key, index int, height float32) bool {
	tk := lobetheme.TokensOf(c)
	active := s.railTab() == tab
	b := ui.ButtonBase(c).Row().FillWidth().Height(height).Padding(0, 11, 0, 11).Gap(9).
		Radius(10).AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer).Transition(motion.Fade)
	weight := 500
	fgTarget, numTarget := tk.TextSecondary, tk.TextTertiary
	hovered := b.Hovered()
	switch {
	case active:
		fgTarget, numTarget, weight = tk.BgBase, tint(tk.BgBase, 0.55), 600
	case hovered:
		b = b.Background(tk.FillSecondary)
		fgTarget, numTarget = tk.Text, tk.TextSecondary
	}
	fg := b.AnimateColor("tab-fg", fgTarget, motion.Color)
	num := b.AnimateColor("tab-num", numTarget, motion.Color)
	b.Children(func() {
		ui.Text(c, fmt.Sprintf("%02d", index+1)).FontSize(7.5).LetterSpacing(0.6).Font(monoFont).
			TextColor(num).Width(14).SingleLine()
		ui.Text(c, s.tr(label)).FontSize(12.5).FontWeight(weight).LetterSpacing(0.2).
			TextColor(fg).SingleLine()
		if active {
			ui.Box(c).Grow(1).Basis(0)
			mark := ui.Box(c).Size(14, 14).Shrink(0)
			mark.Draw(func(p *ui.Painter, r ui.Rect) { drawGrassMark(p, r, tint(fg, 0.65)) })
		}
	})
	if b.Clicked() {
		s.SelectTab(tab)
	}
	return hovered
}

// sidebarSubpages 绘制当前主标签下的分组子页目录。
func (s *State) sidebarSubpages(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	ui.Column(c).Key(s.railTab()).FillWidth().Transition(motion.Subpage).Padding(0, 10, 0, 10).Children(func() {
		for _, group := range navGroups(s.railTab()) {
			visible := make([]Page, 0, len(group.pages))
			for _, p := range group.pages {
				if s.pageVisible(p) {
					visible = append(visible, p)
				}
			}
			if len(visible) == 0 {
				continue
			}
			if group.key != "" {
				ui.Text(c, strings.ToUpper(s.tr(group.key))).FontSize(7.5).LetterSpacing(1.8).Font(monoFont).
					TextColor(tk.TextTertiary).Padding(7, 10, 2, 10).SingleLine()
			}
			for _, p := range visible {
				s.sidebarSubRow(c, p)
			}
		}
	})
}

// sidebarSubRow 绘制一行子页目录；当前子页用主色文字与前导圆点标出。
func (s *State) sidebarSubRow(c *ui.Context, p Page) {
	tk := lobetheme.TokensOf(c)
	active := s.Page == p
	b := ui.ButtonBase(c).Row().FillWidth().Height(24).Padding(0, 10, 0, 15).Gap(7).
		Radius(8).AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer)
	weight := 400
	fgTarget, dotTarget := tk.TextSecondary, ui.Transparent
	switch {
	case active:
		fgTarget, dotTarget, weight = tk.PrimaryTextActive, tk.Primary, 600
	case b.Hovered():
		fgTarget = tk.Text
	}
	fg := b.AnimateColor("sub-fg", fgTarget, motion.Color)
	dot := b.AnimateColor("sub-dot", dotTarget, motion.Color)
	b.Children(func() {
		ui.Box(c).Size(3, 3).Radius(1.5).Background(dot).Shrink(0)
		ui.Text(c, s.tr(LabelKey(p))).FontSize(11.5).FontWeight(weight).TextColor(fg).SingleLine()
	})
	lift := float32(0)
	if b.Hovered() && !active {
		lift = 2
	}
	b = b.AnimatePose(ui.Pose{X: lift}, motion.Spring)
	if b.Clicked() {
		s.Select(p)
	}
}

// sidebarFooter 绘制侧栏底部：左下角常驻明暗切换按钮，右侧是版本号。
func (s *State) sidebarFooter(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Padding(9, 18, 11, 18).Children(func() {
		s.sidebarThemeToggle(c)
		ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
			mark := ui.Box(c).Size(14, 14).Shrink(0)
			mark.Draw(func(p *ui.Painter, r ui.Rect) { drawGrassMark(p, r, tk.Primary) })
			ui.Text(c, brandName+" "+s.versionText()).FontSize(7.5).LetterSpacing(1).Font(monoFont).
				TextColor(tk.TextTertiary).SingleLine()
		})
	})
}

// pageHeader 绘制页面抬头：主色圆点 + 英文路径眉题，页面名与灰色续句组成两行大标题。
func (s *State) pageHeader(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	tab := s.railTab()
	tabKey := tabLabelKey(tab)
	pageKey := LabelKey(s.Page)
	en := i18n.New(i18n.LangEnglish)
	eyebrow := fmt.Sprintf("%02d / %s", int(tab)+1, strings.ToUpper(en.T(tabKey)))
	if pageKey != "" && pageKey != tabKey {
		eyebrow += " · " + strings.ToUpper(en.T(pageKey))
	}
	ui.Column(c).FillWidth().Gap(0).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			mark := ui.Box(c).Size(14, 14).Shrink(0)
			markColor := mark.AnimateColor("head-dot", tk.Primary, motion.ThemeColor)
			mark.Draw(func(p *ui.Painter, r ui.Rect) { drawGrassMark(p, r, markColor) })
			eb := ui.Text(c, eyebrow).FontSize(7.5).LetterSpacing(2.2).Font(monoFont).SingleLine()
			eb.TextColor(eb.AnimateColor("head-eyebrow", tk.TextTertiary, motion.ThemeColor))
		})
		lead := ui.Text(c, s.tr(pageKey)).FontSize(27).FontWeight(700).LetterSpacing(-0.4).SingleLine()
		lead.TextColor(lead.AnimateColor("head-lead", tk.Text, motion.ThemeColor))
		if info, ok := lookupPage(s.Page); ok && info.tagline != "" {
			ui.Text(c, s.tr(info.tagline)).FontSize(27).FontWeight(700).LetterSpacing(-0.4).
				TextColor(tk.TextQuaternary).SingleLine()
		}
	})
}

// pageBody 绘制右侧滚动内容区：页面抬头、错误条与圆角卡片分节；点阵由窗口根视图统一绘制。
func (s *State) pageBody(c *ui.Context) {
	layout.ScrollArea(c, layout.ScrollAreaProps{}, func() {
		col := ui.Column(c).Key(pageKey{s.Page}).FillWidth().Transition(motion.Page).Padding(16, 26, 14, 24).Gap(10)
		col.Children(func() {
			s.pageHeader(c)
			s.uiErrorBanner(c)
			s.pageContent(c)
		})
	}).Fill()
}

// themeFlash 绘制主题切换的满窗色块：整个窗口先变为旧主色实心色块，再缓慢渐变到新主色，
// 停留片刻后淡开露出新主题界面；由覆盖全窗的纯色层承载动画、穿透点击，完成即不再绘制。
func (s *State) themeFlash(c *ui.Context) {
	if !s.themeFlashActive {
		return
	}
	tk := lobetheme.TokensOf(c)
	block := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough()
	// 键随运行编号变化：每次切换都新建关键帧序列，从满窗旧主色的进度 0 重播。
	progress := block.Keyframes(themeFlashKey(s.themeRun), motion.ThemeFlash(), ui.KeyframeOptions{Run: s.themeRun})
	if progress >= 1 {
		s.themeFlashActive = false
		return
	}
	alpha := motion.FlashAlpha(progress)
	base := motion.MixColor(s.fromAccent, tk.Primary, motion.FlashColorT(progress))
	block.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, ui.RGBA(base.R, base.G, base.B, alpha), 0)
	})
}

// pageContent 按当前页分发到具体页面。
func (s *State) pageContent(c *ui.Context) {
	switch s.Page {
	case PageLaunch:
		s.viewLaunch(c)
	case PageInstances:
		s.viewInstances(c)
	case PageLogs:
		s.viewLogs(c)
	case PageCrash:
		s.viewCrash(c)
	case PageHelp:
		s.viewHelp(c)
	case PageAccounts:
		s.viewAccounts(c)
	case PageInstanceSettings:
		s.viewInstanceSettings(c)
	case PageSaves:
		s.viewSaves(c)
	case PageTasks:
		s.viewTasks(c)
	case PageMultiplayer:
		s.viewMultiplayer(c)
	case PageToolsTest:
		s.viewToolsTest(c)
	default:
		if s.Page >= PageDownloadInstall && s.Page <= PageDownloadLiteLoader {
			s.viewDownload(c)
			return
		}
		s.viewSetup(c)
	}
}

// tr 是取文案的简写。
func (s *State) tr(key i18n.Key) string { return s.Tr.T(key) }

// versionText 返回带 v 前缀的版本号；未注入版本时显示 dev。
func (s *State) versionText() string {
	v := s.Version
	if v == "" {
		v = "dev"
	}
	if v[0] == 'v' || v[0] == 'V' {
		return v
	}
	return "v" + v
}

// firstRune 返回字符串首字符，用于头像占位。
func firstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return s
}

// Run 打开主窗口并阻塞直到应用退出。
func (s *State) Run() error {
	mygo.App.WhenReady(func() {
		opts := mygo.WindowOptions{
			Title:     s.tr(i18n.AppTitle),
			Width:     850,
			Height:    500,
			MinWidth:  810,
			MinHeight: 470,
			Frameless: true,
			Content:   ui.View(s.View),
		}
		// 外观（透明、毛玻璃）必须在建窗时决定，运行时改不了。
		if s.Theme != nil {
			s.Theme.ApplyWindow(&opts)
		}
		s.win = mygo.NewWindow(opts)
		s.win.OnFileDrop(func(e *mygo.FileDropEvent) {
			if e == nil || len(e.Paths) == 0 {
				return
			}
			select {
			case s.drops <- append([]string(nil), e.Paths...):
			default:
			}
		})
	})
	return mygo.App.Run()
}
