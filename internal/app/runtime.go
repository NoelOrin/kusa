package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/log"
	"github.com/NoelOrin/kusa/internal/mc/auth"
	"github.com/NoelOrin/kusa/internal/mc/comp"
	"github.com/NoelOrin/kusa/internal/mc/install"
	"github.com/NoelOrin/kusa/internal/mc/instance"
	"github.com/NoelOrin/kusa/internal/mc/java"
	"github.com/NoelOrin/kusa/internal/mc/launch"
	"github.com/NoelOrin/kusa/internal/mc/launch/analysis"
	"github.com/NoelOrin/kusa/internal/mc/link"
	"github.com/NoelOrin/kusa/internal/mc/loader"
	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/mc/version"
	"github.com/NoelOrin/kusa/internal/net"
	"github.com/NoelOrin/kusa/internal/net/quota"
	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/store"
	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/update"
)

// ErrAlreadyRunning 表示已有另一个 kusa 实例持有单实例锁。
var ErrAlreadyRunning = platform.ErrAlreadyRunning

// Start 按固定顺序完成启动：单实例 → 元数据存储 → 各域装配 → 命令注入 → 事件订阅 → 后台更新检查。
//
// 单实例冲突返回包装后的 ErrAlreadyRunning；其他失败同样明确返回，不静默降级。
func (a *App) Start(ctx context.Context) error {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return fmt.Errorf("app: 已关闭")
	}
	if a.started {
		a.mu.Unlock()
		return nil
	}
	a.started = true
	a.mu.Unlock()

	release, err := a.Platform.Acquire(ctx, "main")
	if err != nil {
		a.mu.Lock()
		a.started = false
		a.mu.Unlock()
		if errors.Is(err, platform.ErrAlreadyRunning) {
			return fmt.Errorf("app: %w", ErrAlreadyRunning)
		}
		return fmt.Errorf("app: 获取单实例锁失败: %w", err)
	}
	a.mu.Lock()
	a.release = release
	a.mu.Unlock()

	if err := a.wire(ctx); err != nil {
		_ = a.Close()
		return err
	}
	return nil
}

// wire 打开存储并装配所有域实例、命令与事件订阅。
func (a *App) wire(ctx context.Context) error {
	st, err := store.Open(filepath.Join(a.DataDir, "state.db"))
	if err != nil {
		return fmt.Errorf("app: 打开元数据存储失败: %w", err)
	}
	if err := st.Migrate(ctx); err != nil {
		_ = st.Close()
		return fmt.Errorf("app: 迁移元数据存储失败: %w", err)
	}
	a.Store = st

	cfg := a.Config
	client, cerr := a.networkClient(cfg)
	if cerr != nil {
		return fmt.Errorf("app: 构造 HTTP 客户端失败: %w", cerr)
	}
	a.netClient = client
	d := net.New(cfg.MaxConcurrentDownloads)
	d.Client = client
	d.Log = a.Log
	d.PreferMojang = cfg.PreferMojang
	d.VerifyCachePath = filepath.Join(a.CacheDir, "verify-cache.json")
	maxConns := cfg.MaxConnections
	if maxConns <= 0 {
		maxConns = 64
	}
	d.Limiter = quota.NewLimiter(maxConns, maxConns, cfg.SpeedLimitKBps)
	a.downloader = d

	fetcher := &httpFetcher{downloader: d, cacheDir: a.CacheDir, gameRoot: a.Root}
	catalog, err := version.NewCatalog(version.CatalogOptions{
		Fetcher:        fetcher,
		CacheDir:       filepath.Join(a.CacheDir, "version"),
		PreferMojang:   cfg.PreferMojang,
		DownloadSource: versionSourceFor(cfg),
		Mirrors:        cfg.DownloadMirrors,
		GameRoot:       a.Root,
	})
	if err != nil {
		return fmt.Errorf("app: 构造版本目录失败: %w", err)
	}
	a.catalog = catalog

	loaders := loader.NewRegistry(fetcher, cfg)
	loaders.CacheDir = filepath.Join(a.CacheDir, "loaders")
	a.loaders = loaders
	a.instances = instance.NewManager(a.Root)
	a.migrateLegacyInstanceMeta(ctx)
	a.installer = &install.VersionInstaller{
		Root: a.Root, CacheDir: a.CacheDir, JavaDir: a.JavaDir, Catalog: catalog, Loaders: loaders,
		Downloader: d, Bus: a.Bus, GetConfig: a.configSnapshot,
		Log: a.Log,
	}

	apiClient := comp.NewAPIClient(0)
	apiClient.HTTPClient = client
	a.compAPI = apiClient
	compClient, err := comp.New(comp.Options{
		Config:     cfg,
		Keys:       comp.BuiltinKeyProvider{},
		Store:      comp.NewCacheStore(filepath.Join(a.CacheDir, "comp")),
		Downloader: d,
		API:        apiClient,
	})
	if err != nil {
		return fmt.Errorf("app: 构造资源项目客户端失败: %w", err)
	}
	a.comp = compClient

	authMeta := &accountStore{store: st}
	msProvider := auth.NewMicrosoftProvider(a.Platform)
	msProvider.Client = client
	yggProvider := auth.NewYggdrasilProvider(auth.DefaultYggdrasilServer)
	yggProvider.Client = client
	java.SetHTTPClient(client)
	a.auth = auth.NewManager(map[auth.Method]auth.Provider{
		auth.MethodOffline:   auth.NewOfflineProvider(),
		auth.MethodMicrosoft: msProvider,
		auth.MethodYggdrasil: yggProvider,
	}, auth.NewCredentialStore(a.SecretsDir, a.Platform), authMeta)

	a.servers = &serverStore{store: st}
	a.tunnel = &link.ExternalTunnel{
		Starter:   &detachStarter{os: a.Platform},
		StateFile: filepath.Join(a.CacheDir, "tunnel.json"),
	}

	a.checker = update.NewChecker(a.Bus, d, a.CacheDir, cfg.UpdateFeedURL)
	a.checker.Log = a.Log
	a.checker.DevSource = cfg.UpdateDevFeedURL
	a.checker.Channel = cfg.EffectiveUpdateChannel()
	a.checker.PublicKey = cfg.UpdatePublicKey
	a.checker.CurrentVersion = a.Version
	a.checker.Launch = func(ctx context.Context, path string) error {
		executable, err := os.Executable()
		if err != nil {
			return fmt.Errorf("app: 定位当前可执行文件失败: %w", err)
		}
		spec, err := updateInstallSpec(a.Platform.Name(), executable, os.Getpid(), path)
		if err != nil {
			return err
		}
		return a.Platform.DetachProcess(ctx, spec)
	}

	a.baseCtx, a.cancel = context.WithCancel(context.Background())
	a.tasks = newTaskTracker()

	a.Commands = a.buildCommands()
	a.UI.Commands = a.Commands
	a.UI.Settings.ProxyHasPassword = a.proxyPassword() != ""
	a.subscribeEvents()
	_ = a.refreshInstances(ctx)
	a.refreshServers(ctx)
	a.recoverPendingInstalls()

	if a.checker.ShouldAutoCheck() {
		a.updateWG.Add(1)
		go func() {
			defer a.updateWG.Done()
			checkCtx, cancel := context.WithTimeout(a.baseCtx, 15*time.Second)
			defer cancel()
			if _, err := a.checkUpdate(checkCtx, ""); err != nil && !errors.Is(err, update.ErrNotConfigured) {
				a.Log.Warn("更新检查失败", log.KeyErr, err)
			}
		}()
	}
	return nil
}

// subscribeEvents 注册 launch 事件适配器与 UI 订阅。
//
// mc/launch 发布的是 launch.OutputEvent/ExitEvent；UI 只消费 event.LaunchOutput/LaunchExit，
// 因此在这里做一次类型转换后重新发布同名 topic（适配器忽略已是规范类型的载荷，不会递归）。
func (a *App) subscribeEvents() {
	out := a.Bus.Subscribe(event.TopicLaunchOutput, func(payload any) {
		evt, ok := payload.(launch.OutputEvent)
		if !ok {
			return
		}
		a.Bus.Publish(event.TopicLaunchOutput, event.LaunchOutput{
			Instance: evt.SessionID,
			Line:     evt.Line,
			Seq:      uint64(evt.Seq),
			Level:    string(evt.Level),
		})
	})
	exit := a.Bus.Subscribe(event.TopicLaunchExit, func(payload any) {
		evt, ok := payload.(launch.ExitEvent)
		if !ok {
			return
		}
		if evt.RefreshedIdentity != nil {
			a.persistRefreshedIdentity(evt.RefreshedIdentity)
		}
		errText := ""
		if evt.State == launch.StateCrashed && evt.Cause != "" {
			errText = string(evt.Cause)
		}
		if evt.ExitCode != 0 && errText == "" {
			errText = fmt.Sprintf("exit code %d", evt.ExitCode)
		}
		at := time.Now().Unix()
		cause := evt.Cause
		evidence := append([]string(nil), evt.Evidence...)
		analysisEnabled := !a.configSnapshot().Launch.DisableCrashAnalysis
		if a.instances != nil {
			if inst, ierr := a.instances.Get(context.Background(), evt.SessionID); ierr == nil && inst.DisableCrashAnalysis != nil {
				analysisEnabled = !*inst.DisableCrashAnalysis
			}
		}
		if !analysisEnabled {
			cause = analysis.CauseUnknown
			evidence = nil
			if errText == "" || errText == string(evt.Cause) {
				errText = fmt.Sprintf("exit code %d", evt.ExitCode)
			}
		}
		cancelled := evt.State == launch.StateCancelled
		if !cancelled && analysisEnabled && (evt.ExitCode != 0 || evt.State == launch.StateCrashed) {
			a.writeCrash(evt.SessionID, errText, evt.LogPath, evt.CrashReportPath, at, evt.Cause, evt.Evidence)
		}
		a.syncLogRetention(a.configSnapshot().Log)
		a.Bus.Publish(event.TopicLaunchExit, event.LaunchExit{
			Instance:        evt.SessionID,
			Code:            evt.ExitCode,
			Err:             errText,
			At:              at,
			Cause:           string(cause),
			Evidence:        evidence,
			LogPath:         evt.LogPath,
			CrashReportPath: evt.CrashReportPath,
			Cancelled:       cancelled,
		})
	})
	a.unsubs = append(a.unsubs, out, exit)
	if a.UI != nil {
		a.unsubs = append(a.unsubs, a.UI.Subscribe(a.Bus))
	}
}

// persistRefreshedIdentity 把启动期间刷新的令牌回写凭据存储与账号元数据。
func (a *App) persistRefreshedIdentity(id *auth.Identity) {
	if id == nil || a.auth == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := a.auth.Secrets.Save(ctx, id.Account.ID, id.Token); err != nil {
		a.Log.Warn("回写刷新后的令牌失败", "account", id.Account.ID, log.KeyErr, err)
		return
	}
	if err := a.auth.Meta.UpsertAccount(ctx, id.Account); err != nil {
		a.Log.Warn("更新账号元数据失败", "account", id.Account.ID, log.KeyErr, err)
	}
}

// crashRecord 是 logs/crash-*.json 的磁盘格式，字段与 ui.CrashView 对应。
type crashRecord struct {
	At              int64    `json:"at"`
	Instance        string   `json:"instance"`
	Reason          string   `json:"reason"`
	Cause           string   `json:"cause,omitempty"`
	Evidence        []string `json:"evidence,omitempty"`
	LogPath         string   `json:"logPath,omitempty"`
	CrashReportPath string   `json:"crashReportPath,omitempty"`
}

// writeCrash 把崩溃摘要落盘到 logs/crash-*.json，供下次启动的崩溃页读取。
func (a *App) writeCrash(instanceName, reason, logPath, crashReportPath string, at int64, cause analysis.Cause, evidence []string) {
	rec := crashRecord{
		At: at, Instance: instanceName, Reason: reason, Cause: string(cause),
		Evidence: append([]string(nil), evidence...), LogPath: logPath,
		CrashReportPath: crashReportPath,
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		a.Log.Warn("编码崩溃摘要失败", log.KeyErr, err)
		return
	}
	path := filepath.Join(a.LogsDir, fmt.Sprintf("crash-%d.json", time.Now().UnixNano()))
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		a.Log.Warn("写入崩溃摘要失败", "path", path, log.KeyErr, err)
	}
}

// readCrashes 读取 logs/crash-*.json，补全早期未记录 Cause 的崩溃摘要，按时间升序返回。
func (a *App) readCrashes() []ui.CrashView {
	matches, err := filepath.Glob(filepath.Join(a.LogsDir, "crash-*.json"))
	if err != nil {
		return nil
	}
	crashes := make([]ui.CrashView, 0, len(matches))
	for _, path := range matches {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var rec crashRecord
		if err := json.Unmarshal(data, &rec); err != nil {
			continue
		}
		crashes = append(crashes, ui.CrashView{
			At: rec.At, Instance: rec.Instance, Reason: rec.Reason, Cause: rec.Cause,
			Evidence: append([]string(nil), rec.Evidence...), LogPath: rec.LogPath,
			CrashReportPath: rec.CrashReportPath,
		})
	}
	for i := range crashes {
		if crashes[i].Cause == "" && crashes[i].LogPath != "" {
			if cause, evidence, ok := diagnoseLogFile(crashes[i].LogPath); ok {
				crashes[i].Cause = string(cause)
				crashes[i].Evidence = evidence
			}
		}
	}
	sort.Slice(crashes, func(i, j int) bool { return crashes[i].At < crashes[j].At })
	return crashes
}

// cmdListCrashes 供 UI 崩溃页按需读取持久化的崩溃摘要。
func (a *App) cmdListCrashes(ctx context.Context) ([]ui.CrashView, error) {
	_ = ctx
	return a.readCrashes(), nil
}

// diagnoseLogFile 用 launch/analysis 重新解析会话日志，供早期未记录 Cause 的崩溃摘要补全详情。
func diagnoseLogFile(path string) (analysis.Cause, []string, bool) {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return analysis.CauseUnknown, nil, false
	}
	p := &analysis.Parser{}
	var lines []analysis.Line
	for _, raw := range strings.Split(string(data), "\n") {
		lines = append(lines, p.Feed(raw)...)
	}
	lines = append(lines, p.Finish()...)
	diag := analysis.Diagnose(lines, nil)
	return diag.Cause, diag.Evidence, diag.Cause != analysis.CauseUnknown
}

// recoverPendingInstalls 扫描上次异常退出遗留的安装检查点与备份目录，只记录不删除。
func (a *App) recoverPendingInstalls() {
	if matches, err := filepath.Glob(filepath.Join(a.CacheDir, "install", "*.json")); err == nil && len(matches) > 0 {
		for _, path := range matches {
			a.Log.Warn("发现未完成的安装检查点", "path", path)
		}
	}
	if dirs, globErr := filepath.Glob(filepath.Join(a.instances.VersionsRoot(), "*", install.BackupFolderName)); globErr == nil {
		for _, dir := range dirs {
			a.Log.Warn("发现未清理的安装备份", "path", dir)
		}
	}
}

// refreshInstances 用实例目录与分类注册表重建 UI 的实例只读快照；仅由 UI 线程调用。
func (a *App) refreshInstances(ctx context.Context) error {
	if a.UI == nil {
		return nil
	}
	a.mu.Lock()
	a.instancesDirty = false
	a.mu.Unlock()
	a.refreshSystemMemory(ctx)
	insts, err := a.instances.List(ctx)
	if err != nil {
		a.Log.Warn("读取实例列表失败", log.KeyErr, err)
	}
	problems := []string(nil)
	if err != nil {
		problems = strings.Split(err.Error(), "\n")
	}
	views := make([]ui.InstanceView, 0, len(insts))
	catNames := []string{}
	if a.Store != nil {
		if cats, err := a.Store.Categories(ctx); err == nil {
			for _, c := range cats {
				catNames = append(catNames, c.Name)
			}
		}
	}
	dirs := make(map[string]string, len(insts))
	for _, inst := range insts {
		dir, dirErr := a.instances.Dir(inst.Name)
		if dirErr != nil {
			a.Log.Warn("定位实例目录失败", log.KeyInstance, inst.Name, log.KeyErr, dirErr)
			continue
		}
		dirs[inst.Name] = dir
	}
	a.mu.Lock()
	for _, inst := range insts {
		running := false
		if s := a.sessions[inst.Name]; s != nil {
			st := s.State()
			running = st == launch.StateStarting || st == launch.StateRunning
		}
		fullscreen := ui.FullscreenInherit
		if inst.Fullscreen != nil {
			if *inst.Fullscreen {
				fullscreen = ui.FullscreenOn
			} else {
				fullscreen = ui.FullscreenOff
			}
		}
		dir := dirs[inst.Name]
		if dir == "" {
			dir = filepath.Join(a.InstancesDir, inst.Name)
		}
		disableCrash := ui.FullscreenInherit
		if inst.DisableCrashAnalysis != nil {
			if *inst.DisableCrashAnalysis {
				disableCrash = ui.FullscreenOn
			} else {
				disableCrash = ui.FullscreenOff
			}
		}
		lockMemory := ui.FullscreenInherit
		if inst.LockMemory != nil {
			if *inst.LockMemory {
				lockMemory = ui.FullscreenOn
			} else {
				lockMemory = ui.FullscreenOff
			}
		}
		preWait := ui.FullscreenInherit
		if inst.PreLaunchWait != nil {
			if *inst.PreLaunchWait {
				preWait = ui.FullscreenOn
			} else {
				preWait = ui.FullscreenOff
			}
		}
		layout := instance.LayoutFor(a.Root, dir, inst.Isolated)
		gameVersion, loaderID := a.instanceVersionInfo(inst.Name)
		modKind := modKindForVersion(gameVersion)
		switch loaderID {
		case "optifine":
			modKind = memory.KindOptiFine
		case "":
		default:
			modKind = memory.KindModded
		}
		views = append(views, ui.InstanceView{
			Name:            inst.Name,
			VersionID:       inst.Name,
			GameVersion:     gameVersion,
			LoaderID:        loaderID,
			Group:           inst.Category,
			Favorite:        inst.Favorite,
			Hidden:          inst.Hidden,
			Running:         running,
			Dir:             dir,
			ModsDir:         layout.ModsDir,
			SavesDir:        layout.SavesDir,
			Isolated:        inst.Isolated,
			MemoryMode:      inst.EffectiveMemoryMode(),
			MemoryMB:        inst.MemoryMB,
			ModCount:        memory.CountEnabledMods(layout.ModsDir),
			ModKind:         string(modKind),
			JavaPath:        inst.JavaPath,
			GPUPreference:   string(inst.GPUPreference),
			ExtraJVM:        strings.Join(inst.ExtraJVM, " "),
			ExtraGame:       strings.Join(inst.ExtraGame, " "),
			WindowWidth:     inst.WindowWidth,
			WindowHeight:    inst.WindowHeight,
			Fullscreen:      fullscreen,
			AutoJoinServer:  inst.AutoJoinServer,
			MemoryInitialMB: inst.MemoryInitialMB, LockMemory: lockMemory, CustomInfo: inst.CustomInfo,
			PreLaunchCommand: inst.PreLaunchCommand, PreLaunchWait: preWait,
			ProcessPriority: inst.ProcessPriority, IPStack: inst.IPStack, WindowTitle: inst.WindowTitle,
			DisableCrashAnalysis: disableCrash,
		})
	}
	a.mu.Unlock()
	a.UI.Instances = views
	a.UI.InstanceCategories = catNames
	a.UI.InstanceProblems = problems
	selectedValid := false
	for _, v := range views {
		if v.Name == a.UI.SelectedInstance {
			selectedValid = true
			break
		}
	}
	if len(views) == 0 {
		a.UI.SelectedInstance = ""
	} else if !selectedValid {
		// 当前实例被删除或不再存在时自动选中剩余实例。
		a.UI.SelectedInstance = views[0].Name
	}
	return err
}

// markInstancesDirty 标记实例快照过期，由 UI 帧调用 RefreshInstances 重建。
func (a *App) markInstancesDirty() {
	a.mu.Lock()
	a.instancesDirty = true
	a.mu.Unlock()
}

// instancesDirtyNow 返回实例快照是否需要刷新。
func (a *App) instancesDirtyNow() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.instancesDirty
}

// refreshSystemMemory 用轻量平台查询刷新 UI 预览所需的物理内存数据。
func (a *App) refreshSystemMemory(ctx context.Context) {
	if a.UI == nil {
		return
	}
	info, err := a.Platform.Memory(ctx)
	if err != nil {
		a.UI.SystemMemory = ui.MemoryInfoView{}
		return
	}
	a.UI.SystemMemory = ui.MemoryInfoView{TotalBytes: info.TotalBytes, AvailableBytes: info.AvailableBytes}
}

// refreshServers 用 state.db 的服务器记录重建 UI 的服务器快照。
func (a *App) refreshServers(ctx context.Context) {
	if a.UI == nil || a.servers == nil {
		return
	}
	servers, err := link.List(ctx, a.servers)
	if err != nil {
		a.Log.Warn("读取服务器列表失败", log.KeyErr, err)
		return
	}
	views := make([]ui.ServerView, 0, len(servers))
	for _, srv := range servers {
		views = append(views, ui.ServerView{
			ID:        srv.ID,
			Name:      srv.Name,
			Addr:      serverAddr(srv.Addr, srv.Port),
			LatencyMS: srv.LastLatencyMS,
			Err:       srv.LastErr,
		})
	}
	a.UI.Servers = views
}

// serverAddr 把主机与端口拼成 host:port。
func serverAddr(host string, port uint16) string {
	return strings.TrimSpace(host) + ":" + strconv.Itoa(int(port))
}

// CheckUpdate 立即执行一次更新检查，供 CLI 使用。
func (a *App) CheckUpdate(ctx context.Context) (update.Info, error) {
	return a.checkUpdate(ctx, "")
}

// checkUpdate 执行检查并记录最新可用更新，供应用更新命令使用。
// channel 为空时使用当前配置的更新渠道。
func (a *App) checkUpdate(ctx context.Context, channel string) (update.Info, error) {
	if a.checker == nil {
		return update.Info{}, fmt.Errorf("app: 尚未启动")
	}
	if channel == "" {
		channel = a.configSnapshot().EffectiveUpdateChannel()
	}
	info, err := a.checker.CheckChannel(ctx, channel)
	if err != nil {
		return update.Info{}, err
	}
	a.mu.Lock()
	if info.Version == "" {
		a.pendingUpdate = update.Info{}
	} else {
		a.pendingUpdate = info
	}
	a.mu.Unlock()
	return info, nil
}

// FetchAnnouncement 拉取公告文本（带磁盘缓存），供 UI/CLI 使用。
func (a *App) FetchAnnouncement(ctx context.Context, source string) (string, error) {
	if a.downloader == nil {
		return "", fmt.Errorf("app: 尚未启动")
	}
	return update.FetchAnnouncement(ctx, a.downloader, a.CacheDir, source)
}

// Close 按逆序释放：取消后台任务与订阅 → 停止会话 → 关闭存储 → 释放单实例 → 关闭日志文件。
func (a *App) Close() error {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return nil
	}
	a.closed = true
	cancel := a.cancel
	unsubs := append([]func(){}, a.unsubs...)
	a.unsubs = nil
	release := a.release
	a.release = nil
	st := a.Store
	a.Store = nil
	lf := a.logFile
	a.logFile = nil
	started := a.started
	sessions := make([]*launch.Session, 0, len(a.sessions))
	for _, s := range a.sessions {
		if s != nil {
			sessions = append(sessions, s)
		}
	}
	a.sessions = map[string]*launch.Session{}
	a.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	for _, unsub := range unsubs {
		unsub()
	}
	for _, s := range sessions {
		_ = s.Cancel()
	}
	a.updateWG.Wait()
	a.sessionWG.Wait()
	if d := a.downloader; d != nil {
		d.FlushVerifyCache()
	}

	var errs []error
	if st != nil {
		if err := st.Close(); err != nil {
			errs = append(errs, fmt.Errorf("app: 关闭存储失败: %w", err))
		}
	}
	if started && release != nil {
		if err := release(); err != nil {
			errs = append(errs, fmt.Errorf("app: 释放单实例失败: %w", err))
		}
	}
	if lf != nil {
		if err := lf.Close(); err != nil {
			errs = append(errs, fmt.Errorf("app: 关闭日志文件失败: %w", err))
		}
	}
	return errors.Join(errs...)
}
