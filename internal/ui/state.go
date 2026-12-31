package ui

import (
	"sync/atomic"

	"image"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/theme"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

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
	// InstanceCategories 是全部自定义实例分类名称（由 app 快照刷新）。
	InstanceCategories []string
	// InstanceProblems 是无法读取的实例元数据错误列表（如 instance.json 损坏）。
	InstanceProblems []string
	// InstanceSearch 是实例列表搜索关键字。
	InstanceSearch string
	// InstanceSortBy 是分组排序策略：default / name / count。
	InstanceSortBy string
	// InstanceSortDesc 表示分组降序排列（收藏夹始终置顶）。
	InstanceSortDesc bool
	// InstanceHideEmpty 表示隐藏没有实例的自定义分类。
	InstanceHideEmpty bool
	// InstanceShowHidden 表示当前处于「查看隐藏实例」分组模式。
	InstanceShowHidden bool
	// NewInstanceCategory 是新建自定义分类的输入草稿。
	NewInstanceCategory string
	// RenamingCategory 是正在重命名的自定义分类原名；空表示未在重命名。
	RenamingCategory string
	// RenamingCategoryName 是重命名分类的输入草稿。
	RenamingCategoryName string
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
	// TunnelKeyDraft 是组网设置里待保存的 EasyTier 网络密钥（只写不回显）。
	TunnelKeyDraft string
	// TunnelBinaryDraft 是组网设置里待保存的 easytier-core 路径。
	TunnelBinaryDraft string
	// fontFamilies 是惰性加载的系统与已注册字体族名（字体设置下拉用）。
	fontFamilies []string
	// Tunnel 是组网运行态快照。
	Tunnel TunnelView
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
	// skinPreviewImage 是皮肤卡片等距 3D 预览使用的纹理像素。
	skinPreviewImage   image.Image
	skinPreviewFor     string
	skinPreviewLoading bool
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
	// 窗口快捷键闭包按窗口上下文预构建一次，之后每帧复用，避免重复分配闭包。
	shortcutCtx *ui.Context
	shortcuts   []windowShortcut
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
	CompTargetWorld         string
	compTargetWorldFor      string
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
	versionCache          versionListCache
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
	// accountPresetApplied 记录已应用到 Server 的预设标识，避免覆盖用户手填地址。
	accountPresetApplied string
	// AccountDeviceCode 是 Microsoft 设备代码流等待授权时的用户提示；nil 表示当前没有待授权提示。
	AccountDeviceCode *AccountDeviceCodeView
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
	// ModSearch 是实例设置页 Mod 列表的搜索关键字。
	ModSearch           string
	instanceModsFor     string
	instanceModsLoading bool
	// InstanceShots 是当前实例的截图目录快照。
	InstanceShots        []ScreenshotView
	instanceShotsDir     string
	instanceShotsFor     string
	instanceShotsLoading bool
	ShotSelected         string
	shotLoading          string
	shotBitmap           *ui.Bitmap
	reinstalling         bool
	// InstancePacks 是实例的资源包/光影包列表（按目录类型索引）。
	InstancePacks        map[string]PackListView
	instancePacksFor     string
	instancePacksLoading bool
	Saves                []SaveView
	savesFor             string
	savesLoaded          bool
	savesLoading         bool
	// SaveSearch 是存档页的搜索关键字。
	SaveSearch string
	// SaveEditingID 是正在重命名/复制的存档标识；SaveEditMode 为 "rename" 或 "copy"，SaveEditName 是输入的新名称。
	SaveEditingID string
	SaveEditMode  string
	SaveEditName  string
	// SaveDatapacksFor 是展开了数据包列表的存档标识；SaveDatapacks 是缓存的数据包。
	SaveDatapacksFor  string
	SaveDatapacks     []SaveDatapackView
	saveDatapacksLoad bool

	// 服务器自动 Ping 状态：记录进行中与已发起（按 id 对应地址）的请求。
	serverPinging map[int64]bool
	serverPinged  map[int64]string

	// Java 与任务状态。
	JavaRuntimes []JavaView
	javaLoaded   bool
	javaLoading  bool
	// javaScanSeq 是最近一次 Java 扫描序号，旧结果到达时据此丢弃。
	javaScanSeq int
	// javaRunningTasks 是上一帧运行中的 Java 下载任务数，用于任务结束时让列表失效。
	javaRunningTasks int
	Tasks            TaskSnapshotView

	// tabPages 记录每个主标签上次停留的子页。
	tabPages [TabSetup + 1]Page
	// stack 是辅助页面的返回栈。
	stack []Page
	// win 是主窗口，用于文件拖放、隐藏/最小化与窗口尺寸锁定。
	win *mygo.Window
	// events 是事件总线到 UI 帧的投递通道。
	events chan event.Envelope
	// eventDrops 是事件队列写满后丢弃的事件数。
	eventDrops atomic.Uint64
	// results 是异步命令结果回到 UI 帧的通道。
	results chan asyncResult
	// logs 是启动输出的环形缓冲。
	logs *LogRing
	// 崩溃摘要按需加载状态：首次进入崩溃页或日志页时异步读取。
	crashesLoaded  bool
	crashesLoading bool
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
	// toasts 是待展示的分级轻提示，由 View 每帧交给 ToastHost。
	toasts []Toast
}

// NewState 返回默认界面状态。
func NewState(lang string) *State {
	return &State{
		Page:          PageLaunch,
		Tr:            i18n.New(lang),
		AccountName:   "Player",
		tabPages:      [TabSetup + 1]Page{PageLaunch, PageDownloadInstall, PageMultiplayer, PageSetupLaunch},
		events:        make(chan event.Envelope, eventBuffer),
		results:       make(chan asyncResult, 64),
		drops:         make(chan []string, 8),
		logs:          NewLogRing(1000),
		LogLevels:     map[string]bool{},
		LogMaxLines:   1000,
		LogMaxDraft:   1000,
		logMaxSeen:    1000,
		LaunchStages:  map[string]string{},
		SettingsDraft: SettingsDraft{Language: lang},
		CompSource:    "modrinth",
		AccountDraft:  AccountDraft{Method: "offline"},
		Download:      DownloadDraft{Isolated: true},
		tabHover:      -1,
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

// navGroupsByTab 是按主标签分组的二级导航；pageCatalog 是静态表，只在包初始化时构建一次。
var navGroupsByTab = buildNavGroups()

// buildNavGroups 按 pageCatalog 的目录顺序为每个主标签生成分组。
func buildNavGroups() map[Tab][]navGroup {
	groups := make(map[Tab][]navGroup)
	for _, info := range pageCatalog {
		list := groups[info.tab]
		if len(list) == 0 || list[len(list)-1].key != info.group {
			list = append(list, navGroup{key: info.group})
		}
		list[len(list)-1].pages = append(list[len(list)-1].pages, info.page)
		groups[info.tab] = list
	}
	return groups
}

// navGroups 返回指定主标签的子页分组（共享只读切片，调用方不要修改）。
func navGroups(tab Tab) []navGroup { return navGroupsByTab[tab] }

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
			// 隐藏系统标题栏但保留原生窗口控件：macOS 信号灯与 Windows/Linux 标题按钮
			// 由 MyGo 按系统样式绘制，视图按 c.TitleBar() 让位。
			TitleBarStyle:        mygo.TitleBarHidden,
			TitleBarHeight:       titleBarHeight,
			TrafficLightPosition: &mygo.Point{X: titleBarPadLeft, Y: trafficLightTop},
			Content:              ui.View(s.View),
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
