package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"time"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/log"
	"github.com/NoelOrin/kusa/internal/mc/auth"
	"github.com/NoelOrin/kusa/internal/mc/install"
	"github.com/NoelOrin/kusa/internal/mc/instance"
	"github.com/NoelOrin/kusa/internal/mc/java"
	"github.com/NoelOrin/kusa/internal/mc/launch"
	"github.com/NoelOrin/kusa/internal/mc/link"
	"github.com/NoelOrin/kusa/internal/mc/loader"
	"github.com/NoelOrin/kusa/internal/mc/modpack"
	"github.com/NoelOrin/kusa/internal/mc/version"
	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/store"
	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
	updater "github.com/NoelOrin/kusa/internal/update"
)

// buildCommands 把各域方法装配为 ui.Commands，是唯一的接线处。
func (a *App) buildCommands() ui.Commands {
	return ui.Commands{
		Launch:                   a.cmdLaunch,
		InstallVersion:           a.cmdInstallVersion,
		CheckInstall:             a.cmdCheckInstall,
		ListInstallAddonFiles:    a.cmdListInstallAddonFiles,
		InstanceRoot:             func() string { return a.instances.VersionsRoot() },
		ListPackageVersions:      a.cmdListPackageVersions,
		SaveMinecraftVersion:     a.cmdSaveMinecraftVersion,
		SaveMinecraftServer:      a.cmdSaveMinecraftServer,
		SaveLoaderPackage:        a.cmdSaveLoaderPackage,
		ImportModpack:            a.cmdImportModpack,
		SearchComp:               a.cmdSearchComp,
		ListVersions:             a.cmdListMinecraftVersions,
		ListLoaderVersions:       a.cmdListLoaderVersions,
		CompFiles:                a.cmdCompFiles,
		CompProject:              a.cmdCompProject,
		SaveCompFile:             a.cmdSaveCompFile,
		CompFavorites:            a.cmdCompFavorites,
		ToggleCompFavorite:       a.cmdToggleCompFavorite,
		CompFavoriteGroups:       a.cmdCompFavoriteGroups,
		CreateCompFavoriteGroup:  a.cmdCreateCompFavoriteGroup,
		RenameCompFavoriteGroup:  a.cmdRenameCompFavoriteGroup,
		DeleteCompFavoriteGroup:  a.cmdDeleteCompFavoriteGroup,
		SetCompFavoriteGroup:     a.cmdSetCompFavoriteGroup,
		CheckModUpdates:          a.cmdCheckModUpdates,
		UpdateCompMod:            a.cmdUpdateCompMod,
		InstallComp:              a.cmdInstallComp,
		ListAccounts:             a.cmdListAccounts,
		LoginAccount:             a.cmdLoginAccount,
		SetActiveAccount:         a.cmdSetActiveAccount,
		LogoutAccount:            a.cmdLogoutAccount,
		GetAccountSkin:           a.cmdGetAccountSkin,
		UploadAccountSkin:        a.cmdUploadAccountSkin,
		GetInstanceMods:          a.cmdGetInstanceMods,
		ListInstancePacks:        a.cmdListInstancePacks,
		ImportInstancePack:       a.cmdImportInstancePack,
		DeleteInstancePack:       a.cmdDeleteInstancePack,
		ReinstallInstance:        a.cmdReinstallInstance,
		ListInstanceScreenshots:  a.cmdListInstanceScreenshots,
		ReadInstanceScreenshot:   a.cmdReadInstanceScreenshot,
		DeleteInstanceScreenshot: a.cmdDeleteInstanceScreenshot,
		SetModEnabled:            a.cmdSetModEnabled,
		ImportMod:                a.cmdImportMod,
		DeleteMod:                a.cmdDeleteMod,
		TrashMod:                 a.cmdTrashMod,
		SaveInstance:             a.cmdSaveInstance,
		RenameInstance:           a.cmdRenameInstance,
		DeleteInstance:           a.cmdDeleteInstance,
		TrashInstance:            a.cmdTrashInstance,
		ExportInstance:           a.cmdExportInstance,
		ExportModpack:            a.cmdExportModpack,
		ImportInstance:           a.cmdImportInstance,
		CopyInstance:             a.cmdCopyInstance,
		RefreshInstances:         a.cmdRefreshInstances,
		InstancesDirty:           a.instancesDirtyNow,
		CreateInstanceCategory:   a.cmdCreateInstanceCategory,
		RenameInstanceCategory:   a.cmdRenameInstanceCategory,
		DeleteInstanceCategory:   a.cmdDeleteInstanceCategory,
		SetInstanceCategory:      a.cmdSetInstanceCategory,
		ToggleInstanceFavorite:   a.cmdToggleInstanceFavorite,
		SetInstanceHidden:        a.cmdSetInstanceHidden,
		ListSaves:                a.cmdListSaves,
		ImportSave:               a.cmdImportSave,
		DeleteSave:               a.cmdDeleteSave,
		TrashSave:                a.cmdTrashSave,
		ExportSave:               a.cmdExportSave,
		RenameSave:               a.cmdRenameSave,
		CopySave:                 a.cmdCopySave,
		ListSaveDatapacks:        a.cmdListSaveDatapacks,
		ImportSaveDatapack:       a.cmdImportSaveDatapack,
		DeleteSaveDatapack:       a.cmdDeleteSaveDatapack,
		ListJava:                 a.cmdListJava,
		InstallJava:              a.cmdInstallJava,
		AddJava:                  a.cmdAddJava,
		RemoveJava:               a.cmdRemoveJava,
		SnapshotTasks:            a.cmdSnapshotTasks,
		CancelTask:               a.cmdCancelTask,
		CleanProcesses:           a.cmdCleanProcesses,
		RetryTask:                a.cmdRetryTask,
		ListSessions:             a.cmdListSessions,
		CancelLaunch:             a.cmdCancelLaunch,
		KillLaunch:               a.cmdKillLaunch,
		ExportStack:              a.cmdExportStack,
		ExportCrashReport:        a.cmdExportCrashReport,
		CopyCrashReport:          a.cmdCopyCrashReport,
		ListCrashes:              a.cmdListCrashes,
		ExportSettings:           a.cmdExportSettings,
		ImportSettings:           a.cmdImportSettings,
		ListFeedback:             a.cmdListFeedback,
		GetAccountSkinImage:      a.cmdGetAccountSkinImage,
		ReadTextFile:             a.cmdReadTextFile,
		CreateInstance:           a.cmdCreateInstance,
		SaveSettings:             a.cmdSaveSettings,
		SaveTheme:                a.cmdSaveTheme,
		DeleteTheme:              a.cmdDeleteTheme,
		SetThemeMode:             a.cmdSetThemeMode,
		ResetTheme:               a.cmdResetTheme,
		SelectFile:               a.cmdSelectFile,
		SelectPNGFile:            a.cmdSelectPNGFile,
		SelectImageFile:          a.cmdSelectImageFile,
		OpenURL:                  a.cmdOpenURL,
		SelectSavePath:           a.cmdSelectSavePath,
		RevealPath:               a.cmdRevealPath,
		PingServer:               a.cmdPingServer,
		AddServer:                a.cmdAddServer,
		UpdateServer:             a.cmdUpdateServer,
		DeleteServer:             a.cmdDeleteServer,
		CopyServerAddr:           a.cmdCopyServerAddr,
		StartTunnel:              a.cmdStartTunnel,
		StopTunnel:               a.cmdStopTunnel,
		TunnelStatus:             a.cmdTunnelStatus,
		SaveTunnelSettings:       a.cmdSaveTunnelSettings,
		ExportLogs:               a.cmdExportLogs,
		CheckUpdate:              a.cmdCheckUpdate,
		ApplyUpdate:              a.cmdApplyUpdate,
		FetchAnnouncement:        a.cmdFetchAnnouncement,
		CopyText:                 a.cmdCopyText,
	}
}

// activeIdentity 返回活跃账号身份；没有账号时使用本机用户名的离线身份。
func (a *App) activeIdentity(ctx context.Context) (auth.Identity, error) {
	if a.auth != nil {
		id, err := a.auth.Active(ctx)
		if err == nil {
			return id, nil
		}
		if !errors.Is(err, auth.ErrAccountNotFound) {
			return auth.Identity{}, err
		}
	}
	name := "Player"
	if u, err := user.Current(); err == nil && auth.ValidOfflineUsername(u.Username) {
		name = strings.TrimSpace(u.Username)
	}
	return auth.NewOfflineProvider().Login(ctx, auth.LoginRequest{Username: name})
}

// loadManifest 读取已安装版本的完整清单：优先本地合并清单，缺失时回退版本目录。
func (a *App) loadManifest(ctx context.Context, versionID string) (version.Manifest, error) {
	path := filepath.Join(a.Root, "versions", versionID, versionID+".json")
	data, err := os.ReadFile(path)
	if err == nil {
		var head version.Manifest
		if err := json.Unmarshal(data, &head); err != nil {
			return version.Manifest{}, fmt.Errorf("app: 解析版本清单 %s 失败: %w", path, err)
		}
		if head.InheritsFrom == "" {
			return head, nil
		}
		merged, err := version.Resolve(head, func(parent string) (version.Manifest, error) {
			pdata, perr := os.ReadFile(filepath.Join(a.Root, "versions", parent, parent+".json"))
			if perr == nil {
				var m version.Manifest
				if uerr := json.Unmarshal(pdata, &m); uerr != nil {
					return version.Manifest{}, uerr
				}
				return m, nil
			}
			return a.catalog.Fetch(ctx, parent)
		})
		if err != nil {
			return version.Manifest{}, fmt.Errorf("app: 解析版本 %s 继承链失败: %w", versionID, err)
		}
		return merged, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return version.Manifest{}, fmt.Errorf("app: 读取版本清单 %s 失败: %w", path, err)
	}
	if a.catalog == nil {
		return version.Manifest{}, fmt.Errorf("app: 尚未启动")
	}
	merged, err := a.catalog.Resolve(ctx, versionID)
	if err != nil {
		return version.Manifest{}, fmt.Errorf("app: 版本 %s 尚未安装: %w", versionID, err)
	}
	return merged, nil
}

// cmdLaunch 准备并启动一个实例的游戏进程，启动成功后立即返回，进度经事件回传。
// 用户在准备阶段主动取消（取消启动）时静默结束，不作为失败返回。
func (a *App) cmdLaunch(ctx context.Context, name string) (retErr error) {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("app: 启动实例名不能为空")
	}
	if a.baseCtx == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	sessionCtx, cancel, finish, err := a.beginLaunchPreparation(name)
	if err != nil {
		return err
	}
	startedOK := false
	defer func() {
		finish()
		canceled := sessionCtx.Err() != nil
		if !startedOK {
			cancel()
		}
		if retErr != nil && canceled {
			retErr = nil
		}
	}()
	a.publishLaunchStage(name, "resolve")
	inst, err := a.instances.Get(sessionCtx, name)
	if err != nil {
		return err
	}
	manifest, err := a.loadManifest(sessionCtx, inst.Name)
	if err != nil {
		return err
	}
	a.publishLaunchStage(name, "preflight")
	if err := a.ensureLaunchFiles(sessionCtx, manifest, inst.Name); err != nil {
		return err
	}
	a.publishLaunchStage(name, "java")
	cfg := a.configSnapshot()
	adv := a.effectiveLaunchAdvanced(cfg, inst)
	javaCfg := cfg
	if inst.JavaPath != "" {
		javaCfg.JavaPath = inst.JavaPath
	}
	req, ok := java.RequirementFromManifest(manifest)
	if !ok {
		req = java.Requirement{Major: 8}
	}
	rt, err := java.Pick(sessionCtx, javaCfg, req, java.Options{ManagedDir: a.JavaDir})
	if err != nil {
		return fmt.Errorf("app: 启动需要可用的 Java: %w", err)
	}

	env := install.CurrentEnvironment()
	jarPath := a.instanceClientJar(inst.Name)
	classpath, err := version.Classpath(manifest, env, a.Root, version.NativeOverrides{}, jarPath)
	if err != nil {
		return fmt.Errorf("app: 生成 classpath 失败: %w", err)
	}
	identity, err := a.activeIdentity(sessionCtx)
	if err != nil {
		return fmt.Errorf("app: 读取启动身份失败: %w", err)
	}
	dir, err := a.instances.Dir(name)
	if err != nil {
		return fmt.Errorf("app: 读取实例目录失败: %w", err)
	}
	layout := instance.LayoutFor(a.Root, dir, inst.Isolated)
	memInfo, err := a.Platform.Memory(ctx)
	if err != nil {
		memInfo = platform.MemoryInfo{}
	}
	memoryResolution := resolveLaunchMemory(cfg, inst, layout.ModsDir, memInfo, rt.Bits)
	assetsIndex := manifest.Assets
	if manifest.AssetIndex != nil && manifest.AssetIndex.ID != "" {
		assetsIndex = manifest.AssetIndex.ID
	}
	gameAssets := filepath.Join(a.Root, "assets")
	if manifest.Assets == "legacy" || manifest.Assets == "pre-1.6" {
		gameAssets = filepath.Join(a.Root, "assets", "virtual", manifest.Assets)
	}
	vars := launch.Vars{
		VersionName:      manifest.ID,
		VersionType:      manifest.Type,
		GameDirectory:    layout.GameDir,
		AssetsRoot:       filepath.Join(a.Root, "assets"),
		AssetsIndexName:  assetsIndex,
		GameAssets:       gameAssets,
		LibraryDirectory: filepath.Join(a.Root, "libraries"),
		LauncherName:     "kusa",
		LauncherVersion:  a.Version,
	}
	launchCfg := launch.Merge(launch.Defaults{
		ExtraJVM:       cfg.Launch.ExtraJVM,
		ExtraGame:      cfg.Launch.ExtraGame,
		WindowWidth:    cfg.Launch.WindowWidth,
		WindowHeight:   cfg.Launch.WindowHeight,
		Fullscreen:     cfg.Launch.Fullscreen,
		AutoJoinServer: cfg.Launch.AutoJoinServer,
	}, launch.Overrides{
		ExtraJVM:       inst.ExtraJVM,
		ExtraGame:      inst.ExtraGame,
		WindowWidth:    inst.WindowWidth,
		WindowHeight:   inst.WindowHeight,
		Fullscreen:     inst.Fullscreen,
		AutoJoinServer: inst.AutoJoinServer,
	})
	opts := launch.Options{
		JavaPath:         rt.Path,
		Log:              a.Log,
		Manifest:         manifest,
		Classpath:        strings.Join(classpath, string(os.PathListSeparator)),
		NativesDirectory: filepath.Join(a.Root, "versions", inst.Name, "natives"),
		Vars:             vars,
		MemoryMB:         memoryResolution.MemoryMB,
		MemoryInitialMB:  adv.MemoryInitialMB,
		LockMemory:       adv.LockMemory,
		IPStack:          adv.IPStack,
		ExtraJVM:         launchCfg.ExtraJVM,
		ExtraGame:        launchCfg.ExtraGame,
		WindowWidth:      launchCfg.WindowWidth,
		WindowHeight:     launchCfg.WindowHeight,
		Fullscreen:       launchCfg.Fullscreen,
		AutoJoinServer:   launchCfg.AutoJoinServer,
		Env:              &env,
		Auth:             identity,
		AuthProvider:     a.auth.Providers[identity.Token.Method],
		GPUPreference:    inst.GPUPreference,
		GPU:              a.Platform,
		GameDir:          layout.GameDir,
		LogDir:           a.LogsDir,
		SessionID:        name,
	}
	a.publishLaunchStage(name, "prelaunch")
	if err := a.runPreLaunchCommand(sessionCtx, adv.PreLaunchCommand, adv.PreLaunchWait); err != nil {
		return err
	}
	session := launch.NewSession(opts, a.Bus)
	a.mu.Lock()
	if existing := a.sessions[name]; existing != nil {
		st := existing.State()
		if st == launch.StateStarting || st == launch.StateRunning {
			a.mu.Unlock()
			return fmt.Errorf("app: %w", launch.ErrSessionRunning)
		}
	}
	a.sessions[name] = session
	a.mu.Unlock()

	if err := session.Start(sessionCtx); err != nil {
		a.mu.Lock()
		delete(a.sessions, name)
		a.mu.Unlock()
		cancel()
		return fmt.Errorf("app: 启动实例 %q 失败: %w", name, err)
	}
	if pid := session.Info().PID; pid > 0 {
		go a.applyProcessPriority(pid, adv.ProcessPriority)
		if title := windowTitleFor(adv.WindowTitle, name, identity.Account.Username, string(identity.Token.Method)); title != "" {
			go a.applyWindowTitle(sessionCtx, pid, title)
		}
	}
	startedOK = true
	a.sessionWG.Add(1)
	go func() {
		defer a.sessionWG.Done()
		_ = session.Wait()
		a.mu.Lock()
		if a.sessions[name] == session {
			delete(a.sessions, name)
		}
		a.mu.Unlock()
		cancel()
	}()
	return nil
}

// guardInstanceNotRunning 拒绝在运行中会话上执行会改动实例目录的操作。
func (a *App) guardInstanceNotRunning(name string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.preparing[name] != nil {
		return fmt.Errorf("app: %w", launch.ErrSessionRunning)
	}
	if session := a.sessions[name]; session != nil {
		st := session.State()
		if st == launch.StateStarting || st == launch.StateRunning {
			return fmt.Errorf("app: %w", launch.ErrSessionRunning)
		}
	}
	return nil
}

// cmdInstallVersion 安装版本与可选加载器，成功后创建并选中同名实例。
func (a *App) cmdInstallVersion(ctx context.Context, req ui.InstallRequest) error {
	if a.installer == nil || a.instances == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	name := strings.TrimSpace(req.InstanceName)
	if name == "" {
		return fmt.Errorf("app: 实例名称不能为空")
	}
	task, taskCtx := a.beginTask(ctx, "安装 "+name, "install", func(rctx context.Context) error {
		return a.cmdInstallVersion(rctx, req)
	})
	err := a.installVersionTask(taskCtx, task, name, req)
	a.tasks.Finish(task, err)
	return err
}

// installVersionTask 校验组合与附加项、预占实例并执行安装；任一步失败都删除本次创建的实例目录。
func (a *App) installVersionTask(ctx context.Context, task int64, name string, req ui.InstallRequest) error {
	defer a.markInstancesDirty()
	_, rollback, err := a.instances.Reserve(ctx, name)
	if err != nil {
		return err
	}
	sel, addonFiles, err := a.resolveInstallSelection(ctx, req)
	if err != nil {
		_ = rollback()
		return err
	}
	spec := install.VersionSpec{VersionID: strings.TrimSpace(req.VersionID), TargetID: name}
	if sel.MainLoader != "" && sel.MainLoader != loader.Vanilla {
		spec.Main, spec.MainVersion = sel.MainLoader, sel.LoaderVersion
	}
	if sel.OptiFine != "" {
		spec.UseOptiFine, spec.OptiFineVersion = true, sel.OptiFine
	}
	if sel.LiteLoader != "" {
		spec.UseLiteLoader, spec.LiteLoaderVersion = true, sel.LiteLoader
	}
	inst := instance.Instance{
		Name: name, VersionID: name, Isolated: req.Isolated,
	}
	fail := func(orig error) error {
		if delErr := rollback(); delErr != nil && !errors.Is(delErr, instance.ErrNotFound) {
			orig = errors.Join(orig, fmt.Errorf("app: 清理安装实例目录失败: %w", delErr))
		}
		return orig
	}
	installedID, err := a.installer.InstallSelected(ctx, spec, func(p install.Progress) {
		a.tasks.Update(task, "", int64(p.Done), int64(p.Total), 0)
	})
	if err != nil {
		return fail(err)
	}
	inst.VersionID = installedID
	if err := a.instances.Save(context.WithoutCancel(ctx), inst); err != nil {
		return fail(fmt.Errorf("app: 保存实例版本失败: %w", err))
	}
	instanceDir, err := a.instances.Dir(inst.Name)
	if err != nil {
		return fail(err)
	}
	if err := a.installAddons(ctx, task, instanceDir, inst, addonFiles); err != nil {
		return fail(err)
	}
	return nil
}

// cmdImportModpack 导入本地整合包：版本与游戏文件都直接落到 versions/<实例名>。
func (a *App) cmdImportModpack(ctx context.Context, path string) (err error) {
	defer a.markInstancesDirty()
	task, taskCtx := a.beginTask(ctx, "导入 "+filepath.Base(path), "modpack", func(rctx context.Context) error {
		return a.cmdImportModpack(rctx, path)
	})
	defer func() { a.tasks.Finish(task, err) }()
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("app: 整合包路径不能为空")
	}
	archive, cleanup, err := modpack.Unwrap(taskCtx, path, 2)
	if err != nil {
		return err
	}
	defer cleanup()
	manifest, err := modpack.Inspect(archive)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(manifest.Name)
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if err := instance.ValidateName(name); err != nil {
		return err
	}
	if strings.TrimSpace(manifest.MCVersion) == "" {
		return fmt.Errorf("app: 整合包缺少 Minecraft 版本信息: %w", modpack.ErrInvalidPack)
	}
	instDir, rollback, err := a.instances.Reserve(taskCtx, name)
	if err != nil {
		return err
	}
	err = modpack.Install(taskCtx, archive, manifest, modpack.Options{
		InstanceDir: instDir,
		Env:         "client",
		Installer:   modpackInstanceInstaller{in: a.installer, targetID: name},
		Resolver:    compFileResolver{client: a.comp},
		Downloader:  a.downloader,
		OnProgress: func(p modpack.Progress) {
			a.tasks.Update(task, p.Step, int64(p.Done), int64(p.Total), 0)
			a.Bus.Publish(event.TopicInstallProgress, event.InstallProgress{
				VersionID: manifest.MCVersion, Step: p.Step, Done: p.Done, Total: p.Total,
			})
		},
	})
	if err != nil {
		_ = rollback()
		return fmt.Errorf("app: 导入整合包失败: %w", err)
	}
	if err := a.instances.Save(context.WithoutCancel(ctx), instance.Instance{
		Name: name, VersionID: name, Isolated: true,
	}); err != nil {
		_ = rollback()
		return err
	}
	return nil
}

// modpackInstanceInstaller 把整合包的游戏与加载器安装直接定位到实例版本目录。
type modpackInstanceInstaller struct {
	in       *install.VersionInstaller
	targetID string
}

func (m modpackInstanceInstaller) InstallVersion(ctx context.Context, versionID, loaderID, loaderVersion string, onProgress func(install.Progress)) error {
	spec := install.VersionSpec{VersionID: versionID, TargetID: m.targetID}
	switch kind := loader.Kind(strings.TrimSpace(loaderID)); kind {
	case "", loader.Vanilla:
	case loader.OptiFine:
		spec.UseOptiFine, spec.OptiFineVersion = true, loaderVersion
	case loader.LiteLoader:
		spec.UseLiteLoader, spec.LiteLoaderVersion = true, loaderVersion
	default:
		spec.Main, spec.MainVersion = kind, loaderVersion
	}
	_, err := m.in.InstallSelected(ctx, spec, onProgress)
	return err
}

func (a *App) cmdCreateInstance(ctx context.Context, name, versionID string) error {
	if _, err := a.instances.Create(ctx, instance.Instance{
		Name: strings.TrimSpace(name), VersionID: strings.TrimSpace(versionID), Isolated: true,
	}); err != nil {
		return err
	}
	a.markInstancesDirty()
	return nil
}

// instanceClientJar 返回实例客户端 jar；实例目录无 jar 时沿 inheritsFrom 查找本地父版本 jar。
func (a *App) instanceClientJar(id string) string {
	current := id
	seen := map[string]bool{}
	for current != "" && !seen[current] {
		seen[current] = true
		dir := filepath.Join(a.Root, "versions", current)
		jar := filepath.Join(dir, current+".jar")
		if info, err := os.Stat(jar); err == nil && !info.IsDir() {
			return jar
		}
		data, err := os.ReadFile(filepath.Join(dir, current+".json"))
		if err != nil {
			break
		}
		var head version.Manifest
		if err := json.Unmarshal(data, &head); err != nil {
			break
		}
		current = head.InheritsFrom
	}
	if gv := a.localGameVersion(id); gv != "" && gv != id {
		gvJar := filepath.Join(a.Root, "versions", gv, gv+".jar")
		if info, err := os.Stat(gvJar); err == nil && !info.IsDir() {
			return gvJar
		}
	}
	return filepath.Join(a.Root, "versions", id, id+".jar")
}

// cmdSaveSettings 把设置页快照合并回配置并交给 SetConfig 持久化。
func (a *App) cmdSaveSettings(ctx context.Context, s ui.SettingsView) error {
	cfg := a.configSnapshot()
	if s.Language != "" {
		cfg.Language = s.Language
	}
	if s.DownloadSource != "" {
		cfg.DownloadSource = s.DownloadSource
	}
	cfg.DownloadMirrors = append([]string(nil), s.DownloadMirrors...)
	cfg.AnnouncementURL = s.AnnouncementURL
	oldChannel := cfg.EffectiveUpdateChannel()
	cfg.UpdateFeedURL = s.UpdateFeedURL
	cfg.UpdateDevFeedURL = s.UpdateDevFeedURL
	cfg.UpdatePublicKey = s.UpdatePublicKey
	if s.UpdateChannel != "" {
		cfg.UpdateChannel = s.UpdateChannel
	}
	if cfg.EffectiveUpdateChannel() != oldChannel {
		a.mu.Lock()
		a.pendingUpdate = updater.Info{}
		a.mu.Unlock()
	}
	cfg.JavaPath = s.JavaPath
	cfg.PreferMojang = s.PreferMojang
	cfg.MaxConcurrentDownloads = s.MaxConcurrentDownloads
	cfg.MaxConnections = s.MaxConnections
	cfg.SpeedLimitKBps = s.SpeedLimitKBps
	cfg.UI.MaxLogLines = s.MaxLogLines
	cfg.Launch.DisableCrashAnalysis = s.DisableCrashAnalysis
	cfg.Launch.MemoryMode = s.MemoryMode
	if cfg.Launch.MemoryMode == "" {
		cfg.Launch.MemoryMode = config.MemoryModeAuto
	}
	cfg.Launch.MemoryMB = s.DefaultMemoryMB
	cfg.Launch.ExtraJVM = strings.Fields(s.ExtraJVM)
	cfg.Launch.ExtraGame = strings.Fields(s.ExtraGame)
	cfg.Launch.WindowWidth = s.WindowWidth
	cfg.Launch.WindowHeight = s.WindowHeight
	cfg.Launch.Fullscreen = s.Fullscreen
	cfg.Launch.AutoJoinServer = strings.TrimSpace(s.AutoJoinServer)
	applyExtendedSettings(&cfg, s)
	if s.ProxyPassword != "" {
		if err := store.PutSecret(ctx, a.SecretsDir, a.Platform, "proxy.password", []byte(s.ProxyPassword)); err != nil {
			return fmt.Errorf("app: 保存代理密码失败: %w", err)
		}
	}
	if s.ThemeName != "" {
		spec, ok := a.Themes[s.ThemeName]
		if !ok {
			return fmt.Errorf("app: 未知主题 %q", s.ThemeName)
		}
		cfg.Theme = spec
	}
	if err := a.SetConfig(ctx, cfg); err != nil {
		return err
	}
	if a.UI != nil && a.UI.Theme != nil {
		a.UI.Theme.SetFontFamily(cfg.UI.FontFamily)
	}
	return nil
}

// cmdSelectFile 弹出系统文件选择框；用户取消时返回空路径与 nil。
func (a *App) cmdSelectFile(ctx context.Context) (string, error) {
	path, err := a.Platform.OpenFile(ctx, platform.FileDialogSpec{Title: "kusa"})
	if errors.Is(err, platform.ErrDialogCanceled) {
		return "", nil
	}
	return path, err
}

// cmdSelectPNGFile 弹出仅过滤 PNG 的文件选择框；用户取消时返回空路径与 nil。
func (a *App) cmdSelectPNGFile(ctx context.Context) (string, error) {
	path, err := a.Platform.OpenFile(ctx, platform.FileDialogSpec{
		Title:  "kusa",
		Filter: "PNG 图片 (*.png)|*.png",
	})
	if errors.Is(err, platform.ErrDialogCanceled) {
		return "", nil
	}
	return path, err
}

// cmdOpenURL 校验后用系统默认程序打开 http/https 链接。
func (a *App) cmdOpenURL(ctx context.Context, raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("app: 链接 %q 不是合法的 http/https 地址", raw)
	}
	return a.Platform.OpenURL(ctx, u.String())
}

// cmdCheckUpdate 立即检查一次更新并转换成 UI 快照。
func (a *App) cmdCheckUpdate(ctx context.Context, channel string) (ui.UpdateView, error) {
	info, err := a.checkUpdate(ctx, channel)
	if err != nil {
		return ui.UpdateView{}, err
	}
	if info.Version == "" {
		return ui.UpdateView{}, nil
	}
	return ui.UpdateView{
		Available: true, Version: info.Version, URL: info.URL, Notes: info.Notes, PublishedAt: info.PublishedAt,
	}, nil
}

// cmdApplyUpdate 下载、校验并安装最近检查到的可用更新，进度写入任务与事件。
func (a *App) cmdApplyUpdate(ctx context.Context) error {
	if a.checker == nil || a.tasks == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	a.mu.Lock()
	if a.applyingUpdate {
		a.mu.Unlock()
		return fmt.Errorf("app: 更新正在进行中")
	}
	info := a.pendingUpdate
	if strings.TrimSpace(info.Version) == "" {
		a.mu.Unlock()
		return fmt.Errorf("app: 当前没有可安装的更新，请先检查更新")
	}
	a.applyingUpdate = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.applyingUpdate = false
		a.mu.Unlock()
	}()

	tr := i18n.New(a.configSnapshot().Language)
	task, taskCtx := a.beginTask(ctx, tr.T(i18n.SetupUpdateTaskName)+" "+info.Version, "update", func(rctx context.Context) error {
		return a.cmdApplyUpdate(rctx)
	})
	err := a.checker.ApplyWithProgress(taskCtx, info, func(p updater.ApplyProgress) {
		a.tasks.Update(task, tr.T(updateStageKey(p.Stage)), p.Done, p.Total, p.SpeedBPS)
	})
	a.tasks.Finish(task, err)
	if err == nil {
		a.mu.Lock()
		if a.pendingUpdate.Version == info.Version {
			a.pendingUpdate = updater.Info{}
		}
		a.mu.Unlock()
	}
	return err
}

// updateStageKey 把更新应用阶段映射到任务步骤文案。
func updateStageKey(stage string) i18n.Key {
	switch stage {
	case event.UpdateStageVerifying:
		return i18n.SetupUpdateVerifying
	case event.UpdateStageInstalling:
		return i18n.SetupUpdateInstalling
	default:
		return i18n.SetupUpdateDownloading
	}
}

// cmdFetchAnnouncement 用配置的公告源拉取公告文本。
func (a *App) cmdFetchAnnouncement(ctx context.Context) (string, error) {
	return a.FetchAnnouncement(ctx, a.configSnapshot().AnnouncementURL)
}

// cmdRevealPath 在系统文件管理器中定位路径。
func (a *App) cmdRevealPath(ctx context.Context, path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("app: 定位路径不能为空")
	}
	return a.Platform.RevealInFileManager(ctx, path)
}

// cmdPingServer 查询服务器状态；查询失败写入 ServerView.Err 供列表展示。
func (a *App) cmdPingServer(ctx context.Context, id int64, addr string) (ui.ServerView, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return ui.ServerView{}, fmt.Errorf("app: 服务器地址不能为空")
	}
	if err := ctx.Err(); err != nil {
		return ui.ServerView{}, err
	}
	st, err := link.Ping(ctx, addr, 5*time.Second)
	if err != nil {
		return ui.ServerView{ID: id, Addr: addr, Err: err.Error()}, nil //nolint:nilerr // Ping 失败通过 ServerView.Err 展示
	}
	return ui.ServerView{
		ID:        id,
		Addr:      addr,
		MOTD:      st.MOTD,
		Version:   st.Version,
		Online:    st.PlayersOnline,
		Max:       st.PlayersMax,
		LatencyMS: st.Latency.Milliseconds(),
	}, nil
}

// cmdAddServer 校验并保存一条服务器记录。
func (a *App) cmdAddServer(ctx context.Context, name, addr string) error {
	if _, err := link.Add(ctx, a.servers, name, addr); err != nil {
		return err
	}
	a.refreshServers(ctx)
	return nil
}

// cmdStartTunnel 用 secrets/ 中的 EasyTier 配置加入指定网络。
func (a *App) cmdStartTunnel(ctx context.Context, network string) error {
	network = strings.TrimSpace(network)
	if a.tunnel == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	if network == "" {
		return fmt.Errorf("app: 组网网络名不能为空")
	}
	if st, err := a.tunnel.Status(ctx); err == nil && st.Running {
		if st.Network == network {
			return fmt.Errorf("%w: %s", link.ErrTunnelAlreadyRunning, st.Network)
		}
		return fmt.Errorf("%w（当前网络: %s），请先停止组网再加入新网络", link.ErrTunnelAlreadyRunning, st.Network)
	}
	key, err := store.GetSecret(ctx, a.SecretsDir, a.Platform, "easytier_key")
	if err != nil || len(key) == 0 {
		return fmt.Errorf("app: 尚未配置 EasyTier 网络密钥，请在本页「组网设置」填写: %w", link.ErrUnsupported)
	}
	binaryPath := ""
	if binary, err := store.GetSecret(ctx, a.SecretsDir, a.Platform, "easytier_binary"); err == nil {
		binaryPath = strings.TrimSpace(string(binary))
	}
	if binaryPath == "" {
		path, lookErr := exec.LookPath("easytier-core")
		if lookErr != nil {
			return fmt.Errorf("app: 未找到 easytier-core，请在本页「组网设置」填写路径，或将其加入 PATH: %w", link.ErrBinaryNotFound)
		}
		binaryPath = path
	}
	return a.tunnel.Start(ctx, link.TunnelConfig{Binary: binaryPath, Network: network, Key: string(key)})
}

// cmdStopTunnel 停止当前 EasyTier 隧道并清理状态文件。
func (a *App) cmdStopTunnel(ctx context.Context) error {
	if a.tunnel == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	return a.tunnel.Stop(ctx)
}

// cmdTunnelStatus 返回当前隧道运行状态、网络名与已保存的组网配置。
func (a *App) cmdTunnelStatus(ctx context.Context) (ui.TunnelView, error) {
	if a.tunnel == nil {
		return ui.TunnelView{}, fmt.Errorf("app: 尚未启动")
	}
	st, err := a.tunnel.Status(ctx)
	if err != nil {
		return ui.TunnelView{}, err
	}
	view := ui.TunnelView{Running: st.Running, Network: st.Network}
	if key, err := store.GetSecret(ctx, a.SecretsDir, a.Platform, "easytier_key"); err == nil && len(key) > 0 {
		view.KeySet = true
	}
	if binary, err := store.GetSecret(ctx, a.SecretsDir, a.Platform, "easytier_binary"); err == nil {
		view.Binary = strings.TrimSpace(string(binary))
	}
	return view, nil
}

// cmdSaveTunnelSettings 保存 EasyTier 组网设置：网络密钥与 easytier-core 路径（空值保持原值）。
func (a *App) cmdSaveTunnelSettings(ctx context.Context, key, binary string) error {
	if a.Platform == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	if key = strings.TrimSpace(key); key != "" {
		if err := store.PutSecret(ctx, a.SecretsDir, a.Platform, "easytier_key", []byte(key)); err != nil {
			return fmt.Errorf("app: 保存 EasyTier 网络密钥失败: %w", err)
		}
	}
	if binary = strings.TrimSpace(binary); binary != "" {
		if err := store.PutSecret(ctx, a.SecretsDir, a.Platform, "easytier_binary", []byte(binary)); err != nil {
			return fmt.Errorf("app: 保存 easytier-core 路径失败: %w", err)
		}
	}
	return nil
}

// cmdCleanProcesses 清理残留的游戏进程。
func (a *App) cmdCleanProcesses(ctx context.Context) error {
	for _, name := range []string{"java", "javaw"} {
		if err := a.Platform.Cleanup(ctx, name); err != nil {
			return err
		}
	}
	return nil
}

// cmdCopyText 把文本写入系统剪贴板。
func (a *App) cmdCopyText(ctx context.Context, text string) error {
	if a.Platform == nil {
		return fmt.Errorf("platform: %w", platform.ErrUnsupported)
	}
	return a.Platform.SetText(ctx, text)
}

// cmdExportLogs 把 logs/ 下的日志合并导出到指定路径。
func (a *App) cmdExportLogs(ctx context.Context, path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("app: 导出日志路径不能为空")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	return log.ExportDir(a.LogsDir, path, home, a.proxyPassword())
}
