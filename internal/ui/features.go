package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// CompQuery 是资源项目检索条件。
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
}

// AccountSkinView 是账号当前皮肤的只读信息。
type AccountSkinView struct {
	PlayerName string
	UUID       string
	TextureURL string
	Model      string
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
}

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

// asyncResult 是后台命令回到 UI 帧的结果。
type asyncResult struct {
	err   error
	after func(error)
}

// spawn 在后台运行命令，并把结果投递回 UI 帧；after 在 UI 线程执行。
func (s *State) spawn(run func(context.Context) error, after func(error)) bool {
	if run == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		if after != nil {
			after(errActionUnavailable)
		}
		return false
	}
	s.LastError = ""
	if s.results == nil {
		s.results = make(chan asyncResult, 64)
	}
	go func() {
		err := run(context.Background())
		s.results <- asyncResult{err: err, after: after}
	}()
	return true
}

// finishAsync 在 UI 线程处理异步结果：错误写 LastError，成功清空，再执行 after。
func (s *State) finishAsync(res asyncResult) {
	switch {
	case errors.Is(res.err, errActionUnavailable):
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
	case res.err != nil:
		s.LastError = res.err.Error()
	default:
		s.LastError = ""
	}
	if res.after != nil {
		res.after(res.err)
	}
}

// refreshLiveState 每帧刷新只读实时状态（任务快照、首次账号加载）。
func (s *State) refreshLiveState() {
	if s.Commands.ListSessions != nil {
		s.Sessions = s.Commands.ListSessions()
	}
	s.applyLauncherVisibility()
	if s.win != nil {
		wantResizable := !s.Settings.LockWindowSize
		if s.win.IsResizable() != wantResizable {
			s.win.SetResizable(wantResizable)
		}
	}
	if s.Settings.MaxLogLines != s.LogMaxLines {
		s.LogMaxLines = s.Settings.MaxLogLines
	}
	if s.logs != nil && s.logs.Limit() != s.LogMaxLines {
		s.logs.Resize(s.LogMaxLines)
	}
	if s.logMaxSeen != s.LogMaxLines {
		s.LogMaxDraft = float64(s.LogMaxLines)
		s.logMaxSeen = s.LogMaxLines
	}
	if s.Commands.SnapshotTasks != nil {
		s.Tasks = s.Commands.SnapshotTasks()
	}
	if !s.announcementLoaded && !s.announcementLoading && s.Commands.FetchAnnouncement != nil {
		s.loadAnnouncement(false)
	}
	if !s.accountsLoaded && !s.accountsLoading && s.Commands.ListAccounts != nil {
		s.loadAccounts()
	}
}

// loadAnnouncement 在后台拉取公告；失败时清空文本，页面回退到静态文案。
func (s *State) loadAnnouncement(force bool) {
	if s.Commands.FetchAnnouncement == nil || s.announcementLoading {
		return
	}
	if s.announcementLoaded && !force {
		return
	}
	s.announcementLoading = true
	var text string
	s.spawn(func(ctx context.Context) error {
		value, err := s.Commands.FetchAnnouncement(ctx)
		if err == nil {
			text = strings.TrimSpace(value)
		}
		return nil
	}, func(error) {
		s.announcementLoading = false
		s.announcementLoaded = true
		s.Announcement = text
	})
}

// refreshAnnouncement 强制重新拉取公告（仍使用磁盘缓存兜底）。
func (s *State) refreshAnnouncement() {
	s.loadAnnouncement(true)
}

// announcementText 返回公告卡正文：有远端内容用远端，否则回退静态文案。
func (s *State) announcementText() string {
	if strings.TrimSpace(s.Announcement) != "" {
		return s.Announcement
	}
	return s.tr(i18n.HomeAnnouncementBody)
}

// loadAccounts 异步加载账号列表。
func (s *State) loadAccounts() {
	if s.Commands.ListAccounts == nil {
		return
	}
	if s.accountsLoading {
		return
	}
	s.accountsLoading = true
	var accounts []AccountView
	var active string
	s.spawn(func(ctx context.Context) error {
		var err error
		accounts, active, err = s.Commands.ListAccounts(ctx)
		return err
	}, func(err error) {
		s.accountsLoading = false
		if err != nil {
			return
		}
		s.accountsLoaded = true
		s.Accounts = accounts
		s.ActiveAccountID = active
		s.applyActiveAccount()
	})
}

// applyActiveAccount 把活跃账号同步到启动页显示。
func (s *State) applyActiveAccount() {
	for _, acc := range s.Accounts {
		if acc.ID == s.ActiveAccountID {
			s.AccountName = acc.Username
			return
		}
	}
}

// loginAccount 按登录草稿异步登录账号。
func (s *State) loginAccount() {
	d := s.AccountDraft
	var logged AccountView
	s.spawn(func(ctx context.Context) error {
		var err error
		logged, err = s.Commands.LoginAccount(ctx, d.Method, strings.TrimSpace(d.Username), d.Password, strings.TrimSpace(d.Server))
		return err
	}, func(err error) {
		if err != nil {
			return
		}
		updated := false
		for i := range s.Accounts {
			if s.Accounts[i].ID == logged.ID {
				s.Accounts[i] = logged
				updated = true
				break
			}
		}
		if !updated {
			s.Accounts = append(s.Accounts, logged)
		}
		s.ActiveAccountID = logged.ID
		s.AccountName = logged.Username
		s.AccountDraft.Password = ""
		s.accountsLoaded = true
		s.loadAccounts()
	})
}

// setActiveAccount 切换活跃账号。
func (s *State) setActiveAccount(id string) {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SetActiveAccount == nil {
			return errActionUnavailable
		}
		if err := s.Commands.SetActiveAccount(ctx, id); err != nil {
			return err
		}
		s.ActiveAccountID = id
		s.applyActiveAccount()
		return nil
	})
}

// logoutAccount 注销账号并重新加载列表。
func (s *State) logoutAccount(id string) {
	s.askConfirm(ConfirmDialog{
		Title:        s.tr(i18n.ModalLogoutTitle),
		Body:         fmt.Sprintf(s.tr(i18n.ModalLogoutBody), id),
		ConfirmLabel: s.tr(i18n.AccountLogout),
		OnConfirm:    func() { s.doLogoutAccount(id) },
	})
}

// doLogoutAccount 执行已确认的注销动作。
func (s *State) doLogoutAccount(id string) {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.LogoutAccount == nil {
			return errActionUnavailable
		}
		if err := s.Commands.LogoutAccount(ctx, id); err != nil {
			return err
		}
		if s.ActiveAccountID == id {
			s.ActiveAccountID = ""
		}
		s.accountsLoaded = false
		s.loadAccounts()
		return nil
	})
}

// loadAccountSkin 异步获取指定账号的当前皮肤信息。
func (s *State) loadAccountSkin(id string) {
	if id == "" || s.skinLoading {
		return
	}
	if s.Commands.GetAccountSkin == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	s.skinLoading = true
	var skin AccountSkinView
	s.spawn(func(ctx context.Context) error {
		var err error
		skin, err = s.Commands.GetAccountSkin(ctx, id)
		return err
	}, func(err error) {
		s.skinLoading = false
		if err != nil {
			return
		}
		s.AccountSkin = skin
		s.skinFor = id
		if skin.Model == "slim" || skin.Model == "classic" {
			s.AccountSkinDraft.Model = skin.Model
		}
	})
}

// uploadAccountSkin 选择本地 PNG 并异步上传到指定账号。
func (s *State) uploadAccountSkin(id string) {
	if id == "" || s.skinUploading {
		return
	}
	if s.Commands.UploadAccountSkin == nil || s.Commands.SelectPNGFile == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	var path string
	s.invoke(func(ctx context.Context) error {
		var err error
		path, err = s.Commands.SelectPNGFile(ctx)
		return err
	})
	if path == "" {
		return
	}
	model := s.AccountSkinDraft.Model
	if model != "slim" && model != "classic" {
		model = "classic"
	}
	s.skinUploading = true
	s.spawn(func(ctx context.Context) error {
		return s.Commands.UploadAccountSkin(ctx, id, path, model)
	}, func(err error) {
		s.skinUploading = false
		if err == nil {
			s.loadAccountSkin(id)
		}
	})
}

// compProjectType 把下载子页映射为资源项目类型。
func compProjectType(p Page) (string, bool) {
	switch p {
	case PageDownloadMod:
		return "mod", true
	case PageDownloadModpack:
		return "modpack", true
	case PageDownloadResourcePack:
		return "resourcepack", true
	case PageDownloadShader:
		return "shader", true
	case PageDownloadDataPack:
		return "datapack", true
	case PageDownloadWorld:
		return "world", true
	default:
		return "", false
	}
}

// compPageSize 是资源检索固定页大小。
const compPageSize = 20

// searchComp 按当前下载页类型异步检索资源项目。
func (s *State) searchComp() {
	projectType, ok := compProjectType(s.Page)
	if !ok {
		return
	}
	if s.CompSearching {
		return
	}
	if s.Commands.SearchComp == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	source := strings.TrimSpace(s.CompSource)
	if source == "" {
		source = "modrinth"
	}
	if source == "modrinth" && projectType == "world" {
		// Modrinth 没有世界存档类型，世界下载自动回退到 CurseForge。
		source = "curseforge"
		s.CompSource = source
	}
	sort := strings.TrimSpace(s.CompSort)
	if sort == "" {
		sort = "relevance"
	}
	page := s.CompPage
	if page < 1 {
		page = 1
	}
	q := CompQuery{
		Source: source, ProjectType: projectType,
		Search: strings.TrimSpace(s.CompSearch), GameVersion: strings.TrimSpace(s.CompVersion),
		Loader:     strings.TrimSpace(s.CompLoader),
		Categories: s.compSelectedCategories(projectType),
		Sort:       sort, Page: page, PageSize: compPageSize,
	}
	s.CompSearching = true
	var projects []CompProjectView
	var total int
	s.spawn(func(ctx context.Context) error {
		var err error
		projects, total, err = s.Commands.SearchComp(ctx, q)
		return err
	}, func(err error) {
		s.CompSearching = false
		if err != nil {
			if s.CompResultPage > 0 {
				s.CompPage = s.CompResultPage
			}
			return
		}
		s.CompResults = projects
		s.CompTotal = total
		s.CompResultsPage = s.Page
		s.CompPage = page
		s.CompResultPage = page
		s.CompFiles = nil
		s.CompFilesProject = ""
	})
}

// compTotalPages 返回当前检索结果的总页数，至少为 1。
func (s *State) compTotalPages() int {
	if s.CompTotal <= 0 {
		return 1
	}
	return (s.CompTotal + compPageSize - 1) / compPageSize
}

// compPrevPage 切换到上一页并重新检索，保留当前结果直到新结果返回。
func (s *State) compPrevPage() {
	if s.CompSearching || s.CompPage <= 1 {
		return
	}
	s.CompPage--
	s.searchComp()
}

// compNextPage 切换到下一页并重新检索，保留当前结果直到新结果返回。
func (s *State) compNextPage() {
	if s.CompSearching || s.CompPage >= s.compTotalPages() {
		return
	}
	s.CompPage++
	s.searchComp()
}

// ensureMinecraftVersions 首次需要时异步加载游戏版本清单。
func (s *State) ensureMinecraftVersions() {
	if s.Commands.ListVersions == nil {
		return
	}
	if s.versionsLoaded || s.VersionsLoading || s.VersionsErr != "" {
		return
	}
	s.VersionsLoading = true
	var list []VersionOptionView
	s.spawn(func(ctx context.Context) error {
		var err error
		list, err = s.Commands.ListVersions(ctx)
		return err
	}, func(err error) {
		s.VersionsLoading = false
		if err != nil {
			s.VersionsErr = err.Error()
			return
		}
		s.VersionsErr = ""
		s.MinecraftVersions = list
		s.versionsLoaded = true
	})
}

// retryMinecraftVersions 在加载失败后重试加载版本清单。
func (s *State) retryMinecraftVersions() {
	if s.VersionsLoading {
		return
	}
	s.VersionsErr = ""
	s.ensureMinecraftVersions()
}

// loaderVersionsKey 返回当前安装草稿需要的加载器版本请求键；空表示不需要加载。
func (s *State) loaderVersionsKey() string {
	if s.Page != PageDownloadInstall {
		return ""
	}
	loaderID := strings.TrimSpace(s.installLoaderOpen)
	if loaderID == "" || loaderID == "vanilla" {
		return ""
	}
	version := strings.TrimSpace(s.Download.VersionID)
	if version == "" {
		return ""
	}
	return loaderID + "@" + version
}

// ensureLoaderVersions 按当前加载器与游戏版本异步加载加载器版本列表。
func (s *State) ensureLoaderVersions() {
	if s.Commands.ListLoaderVersions == nil {
		return
	}
	key := s.loaderVersionsKey()
	if key == "" || key == s.loaderVersionsFor {
		return
	}
	s.loaderVersionsFor = key
	s.LoaderVersionsLoading = true
	s.LoaderVersionsErr = ""
	s.LoaderVersions = nil
	loaderID, gameVersion, _ := strings.Cut(key, "@")
	var list []LoaderVersionView
	s.spawn(func(ctx context.Context) error {
		var err error
		list, err = s.Commands.ListLoaderVersions(ctx, loaderID, gameVersion)
		return err
	}, func(err error) {
		if s.loaderVersionsFor != key {
			return
		}
		s.LoaderVersionsLoading = false
		if err != nil {
			s.LoaderVersionsErr = err.Error()
			return
		}
		s.LoaderVersionsErr = ""
		s.LoaderVersions = list
	})
}

// retryLoaderVersions 在加载失败后重试加载加载器版本。
func (s *State) retryLoaderVersions() {
	if s.LoaderVersionsLoading {
		return
	}
	s.loaderVersionsFor = ""
	s.ensureLoaderVersions()
}

// addonFilesKeyFor 返回附加组件文件列表的请求键。
func (s *State) addonFilesKeyFor(kind string) string {
	return kind + "@" + strings.TrimSpace(s.Download.VersionID)
}

// ensureAddonFiles 首次展开附加组件卡片时异步加载其可选文件。
func (s *State) ensureAddonFiles() {
	if s.installAddonOpen == "" || s.Commands.ListInstallAddonFiles == nil {
		return
	}
	key := s.addonFilesKeyFor(s.installAddonOpen)
	if s.addonFilesKey == key || s.addonFilesLoading || s.addonFilesErr != "" {
		return
	}
	kind, gameVersion := s.installAddonOpen, strings.TrimSpace(s.Download.VersionID)
	s.addonFilesKey = key
	s.addonFilesLoading = true
	s.addonFilesErr = ""
	s.addonFiles = nil
	var files []InstallAddonFileView
	s.spawn(func(ctx context.Context) error {
		var err error
		files, err = s.Commands.ListInstallAddonFiles(ctx, kind, gameVersion)
		return err
	}, func(err error) {
		if s.addonFilesKey != key {
			return
		}
		s.addonFilesLoading = false
		if err != nil {
			s.addonFilesErr = err.Error()
			return
		}
		s.addonFiles = files
	})
}

// retryAddonFiles 在附加组件文件加载失败后重试。
func (s *State) retryAddonFiles() {
	if s.addonFilesLoading {
		return
	}
	s.addonFilesKey = ""
	s.addonFilesErr = ""
	s.ensureAddonFiles()
}

// loadCompFiles 加载选中项目的文件列表。
func (s *State) loadCompFiles(source, projectID string) {
	if s.Commands.CompFiles == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	if s.CompFilesLoading {
		return
	}
	s.CompFilesLoading = true
	var files []CompFileView
	s.spawn(func(ctx context.Context) error {
		var err error
		files, err = s.Commands.CompFiles(ctx, source, projectID)
		return err
	}, func(err error) {
		s.CompFilesLoading = false
		if err != nil {
			return
		}
		s.CompFiles = files
		s.CompFilesProject = projectID
		s.CompFilesSource = source
	})
}

// loadCompFavorites 加载收藏列表。
func (s *State) loadCompFavorites() {
	if s.compFavoritesLoading {
		return
	}
	s.compFavoritesLoading = true
	var favs []CompProjectView
	s.spawn(func(ctx context.Context) error {
		var err error
		favs, err = s.Commands.CompFavorites(ctx)
		return err
	}, func(err error) {
		s.compFavoritesLoading = false
		if err != nil {
			return
		}
		s.CompFavorites = favs
		targets := make([]string, len(favs))
		for i := range favs {
			targets[i] = favs[i].Group
		}
		s.CompFavoriteMoveTargets = targets
		s.compFavoritesLoaded = true
	})
}

// toggleCompFavorite 切换资源项目收藏状态。
func (s *State) toggleCompFavorite(p CompProjectView, on bool) {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.ToggleCompFavorite == nil {
			return errActionUnavailable
		}
		if err := s.Commands.ToggleCompFavorite(ctx, p.Source, p.ID, p.Title, p.Summary, on); err != nil {
			return err
		}
		for i := range s.CompResults {
			if s.CompResults[i].Source == p.Source && s.CompResults[i].ID == p.ID {
				s.CompResults[i].Favorite = on
			}
		}
		s.compFavoritesLoaded = false
		return nil
	})
}

// installComp 下载资源文件（含必需依赖）到当前实例，或导入整合包。
func (s *State) installComp(file CompFileView, projectType string) {
	if s.Commands.InstallComp == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	target := s.SelectedInstance
	gameVersion := ""
	loader := ""
	if inst, ok := s.selectedInstanceView(); ok {
		gameVersion = inst.GameVersion
		if gameVersion == "" {
			gameVersion = inst.VersionID
		}
		loader = instanceLoaderID(inst.VersionID)
	}
	s.spawn(func(ctx context.Context) error {
		if s.Commands.InstallComp == nil {
			return errActionUnavailable
		}
		return s.Commands.InstallComp(ctx, file.Source, projectType, s.CompFilesProject, file.ID, target, gameVersion, loader)
	}, nil)
}

// saveInstanceSettings 保存当前实例设置草稿。
func (s *State) saveInstanceSettings() {
	v := s.InstanceSettingsDraft.View()
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SaveInstance == nil {
			return errActionUnavailable
		}
		if err := s.Commands.SaveInstance(ctx, v); err != nil {
			return err
		}
		s.instanceSettingsSeen = InstanceView{}
		s.instanceModsFor = ""
		return nil
	})
}

// renameInstance 按 NewName 重命名当前实例。
func (s *State) renameInstance() {
	from := s.InstanceSettingsDraft.Name
	to := strings.TrimSpace(s.InstanceSettingsDraft.NewName)
	if to == "" || to == from {
		return
	}
	s.invoke(func(ctx context.Context) error {
		if s.Commands.RenameInstance == nil {
			return errActionUnavailable
		}
		if err := s.Commands.RenameInstance(ctx, from, to); err != nil {
			return err
		}
		s.SelectedInstance = to
		s.InstanceSettingsDraft.Name = to
		s.InstanceSettingsDraft.NewName = to
		s.instanceSettingsSeen = InstanceView{}
		s.instanceModsFor = ""
		return nil
	})
}

// deleteInstance 删除当前实例并返回实例选择页。
func (s *State) deleteInstance() {
	name := s.InstanceSettingsDraft.Name
	if name == "" {
		return
	}
	var trash func(context.Context) error
	if s.Commands.TrashInstance != nil {
		trash = func(ctx context.Context) error { return s.Commands.TrashInstance(ctx, name) }
	}
	permanent := func(ctx context.Context) error {
		if s.Commands.DeleteInstance == nil {
			return errActionUnavailable
		}
		return s.Commands.DeleteInstance(ctx, name)
	}
	s.confirmTrash(name, trash, permanent, func() {
		s.SelectedInstance = ""
		s.instanceSettingsSeen = InstanceView{}
		s.instanceModsFor = ""
		s.Back()
	})
}

// exportInstance 选择导出路径并异步导出当前实例。
func (s *State) exportInstance() {
	name := s.InstanceSettingsDraft.Name
	if name == "" {
		return
	}
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectSavePath == nil {
			return errActionUnavailable
		}
		dest, err := s.Commands.SelectSavePath(ctx, name+".zip")
		if err != nil || dest == "" {
			return err
		}
		s.spawn(func(ctx context.Context) error {
			if s.Commands.ExportInstance == nil {
				return errActionUnavailable
			}
			return s.Commands.ExportInstance(ctx, name, dest)
		}, nil)
		return nil
	})
}

// loadInstanceMods 加载当前实例的 mod 列表。
func (s *State) loadInstanceMods() {
	if s.Commands.GetInstanceMods == nil {
		return
	}
	name := s.InstanceSettingsDraft.Name
	if name == "" || s.instanceModsFor == name || s.instanceModsLoading {
		return
	}
	s.instanceModsLoading = true
	var mods []ModView
	s.spawn(func(ctx context.Context) error {
		var err error
		mods, err = s.Commands.GetInstanceMods(ctx, name)
		return err
	}, func(err error) {
		s.instanceModsLoading = false
		if err != nil {
			return
		}
		s.InstanceMods = mods
		s.instanceModsFor = name
	})
}

// setModEnabled 切换 mod 启停并重新加载列表。
func (s *State) setModEnabled(mod ModView, enabled bool) {
	name := s.InstanceSettingsDraft.Name
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SetModEnabled == nil {
			return errActionUnavailable
		}
		if err := s.Commands.SetModEnabled(ctx, name, mod.FileName, enabled); err != nil {
			return err
		}
		s.instanceModsFor = ""
		s.loadInstanceMods()
		return nil
	})
}

// loadSaves 加载当前实例存档列表。
func (s *State) loadSaves() {
	if s.Commands.ListSaves == nil {
		return
	}
	name := s.SelectedInstance
	if name == "" || (s.savesLoaded && s.savesFor == name) || s.savesLoading {
		return
	}
	s.savesLoading = true
	var saves []SaveView
	s.spawn(func(ctx context.Context) error {
		var err error
		saves, err = s.Commands.ListSaves(ctx, name)
		return err
	}, func(err error) {
		s.savesLoading = false
		if err != nil {
			return
		}
		s.Saves = saves
		s.savesFor = name
		s.savesLoaded = true
	})
}

// importSave 选择存档文件并异步导入当前实例。
func (s *State) importSave() {
	name := s.SelectedInstance
	if name == "" {
		return
	}
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectFile == nil {
			return errActionUnavailable
		}
		path, err := s.Commands.SelectFile(ctx)
		if err != nil || path == "" {
			return err
		}
		s.spawn(func(ctx context.Context) error {
			if s.Commands.ImportSave == nil {
				return errActionUnavailable
			}
			return s.Commands.ImportSave(ctx, name, path)
		}, func(err error) {
			if err == nil {
				s.savesLoaded = false
				s.loadSaves()
			}
		})
		return nil
	})
}

// loadJava 异步探测 Java 运行时列表。
func (s *State) loadJava() {
	if s.Commands.ListJava == nil {
		return
	}
	if s.javaLoading || s.javaLoaded {
		return
	}
	s.javaLoading = true
	var runtimes []JavaView
	s.spawn(func(ctx context.Context) error {
		var err error
		runtimes, err = s.Commands.ListJava(ctx)
		return err
	}, func(err error) {
		s.javaLoading = false
		if err != nil {
			return
		}
		s.JavaRuntimes = runtimes
		s.javaLoaded = true
	})
}

// installJava 异步下载并安装指定主版本 Java。
func (s *State) installJava(major int) {
	if s.Commands.InstallJava == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	s.javaLoading = true
	var rt JavaView
	s.spawn(func(ctx context.Context) error {
		var err error
		rt, err = s.Commands.InstallJava(ctx, major)
		return err
	}, func(err error) {
		s.javaLoading = false
		if err != nil {
			return
		}
		found := false
		for i := range s.JavaRuntimes {
			if s.JavaRuntimes[i].Path == rt.Path {
				s.JavaRuntimes[i] = rt
				found = true
			}
		}
		if !found {
			s.JavaRuntimes = append(s.JavaRuntimes, rt)
		}
		s.javaLoaded = true
		if s.SettingsDraft.JavaPath == "" {
			s.SettingsDraft.JavaPath = rt.Path
		}
	})
}

// checkUpdate 手动检查更新并记录检查中/无更新/可用更新/错误状态。
func (s *State) checkUpdate() {
	if s.UpdateChecking || s.UpdateApply.Active {
		return
	}
	s.UpdateChecking = true
	s.UpdateCheckErr = ""
	var result UpdateView
	s.spawn(func(ctx context.Context) error {
		if s.Commands.CheckUpdate == nil {
			return errActionUnavailable
		}
		var err error
		result, err = s.Commands.CheckUpdate(ctx, s.SettingsDraft.UpdateChannel)
		return err
	}, func(err error) {
		s.UpdateChecking = false
		if err != nil {
			if errors.Is(err, errActionUnavailable) {
				s.UpdateCheckErr = s.tr(i18n.ErrorActionUnavailable)
			} else {
				s.UpdateCheckErr = err.Error()
			}
			return
		}
		s.UpdateCheckErr = ""
		s.UpdateChecked = true
		if !(s.UpdateApply.Ready && s.Update.Version == result.Version) {
			s.UpdateApply = UpdateApplyView{}
		}
		s.Update = result
	})
}

// applyUpdate 下载、校验并安装可用更新，完成后提示手动重启。
func (s *State) applyUpdate() {
	if s.UpdateApply.Active || s.UpdateApply.Ready || s.UpdateChecking || !s.Update.Available {
		return
	}
	s.UpdateApply = UpdateApplyView{Active: true, Stage: event.UpdateStageDownloading}
	s.spawn(func(ctx context.Context) error {
		if s.Commands.ApplyUpdate == nil {
			return errActionUnavailable
		}
		return s.Commands.ApplyUpdate(ctx)
	}, func(err error) {
		s.UpdateApply.Active = false
		s.UpdateApply.Stage = ""
		s.UpdateApply.Done, s.UpdateApply.Total, s.UpdateApply.SpeedBPS = 0, 0, 0
		if err != nil {
			if errors.Is(err, errActionUnavailable) {
				s.UpdateApply.Err = s.tr(i18n.ErrorActionUnavailable)
			} else {
				s.UpdateApply.Err = err.Error()
			}
			return
		}
		s.UpdateApply.Ready = true
		s.UpdateApply.Err = ""
	})
}
