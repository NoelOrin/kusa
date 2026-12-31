package app

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/log"
	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// settingsViewFromConfig 把配置转成 UI 的只读设置快照。
func settingsViewFromConfig(cfg config.Launcher) ui.SettingsView {
	return ui.SettingsView{
		Language:                 cfg.Language,
		ThemeName:                cfg.Theme.Name,
		FontFamily:               cfg.UI.FontFamily,
		DownloadSource:           cfg.DownloadSource,
		DownloadMirrors:          append([]string(nil), cfg.DownloadMirrors...),
		AnnouncementURL:          cfg.AnnouncementURL,
		UpdateFeedURL:            cfg.UpdateFeedURL,
		UpdateDevFeedURL:         cfg.UpdateDevFeedURL,
		UpdateChannel:            cfg.EffectiveUpdateChannel(),
		UpdatePublicKey:          cfg.UpdatePublicKey,
		JavaPath:                 cfg.JavaPath,
		PreferMojang:             cfg.PreferMojang,
		MaxConcurrentDownloads:   cfg.MaxConcurrentDownloads,
		MaxConnections:           cfg.MaxConnections,
		SpeedLimitKBps:           cfg.SpeedLimitKBps,
		MaxLogLines:              cfg.UI.MaxLogLines,
		LogDebug:                 cfg.Log.Debug,
		LogRetainDays:            cfg.Log.RetainDays,
		LogMaxSizeMB:             cfg.Log.MaxSizeMB,
		DisableCrashAnalysis:     cfg.Launch.DisableCrashAnalysis,
		DefaultMemoryMB:          cfg.Launch.MemoryMB,
		MemoryMode:               cfg.Launch.EffectiveMemoryMode(),
		ExtraJVM:                 strings.Join(cfg.Launch.ExtraJVM, " "),
		ExtraGame:                strings.Join(cfg.Launch.ExtraGame, " "),
		WindowWidth:              cfg.Launch.WindowWidth,
		WindowHeight:             cfg.Launch.WindowHeight,
		Fullscreen:               cfg.Launch.Fullscreen,
		AutoJoinServer:           cfg.Launch.AutoJoinServer,
		VersionSource:            cfg.Manage.VersionSource,
		HTTPProtocol:             cfg.Manage.HTTPProtocol,
		AutoSelectInstance:       cfg.Manage.AutoSelectInstance,
		GameRoot:                 cfg.Manage.GameRoot,
		AutoInstallDeps:          cfg.Manage.AutoInstallDeps,
		ModManageStyle:           cfg.Manage.ModManageStyle,
		ProxyMode:                cfg.Network.ProxyMode,
		ProxyURL:                 cfg.Network.ProxyURL,
		ProxyUsername:            cfg.Network.ProxyUsername,
		DoH:                      cfg.Network.DoH,
		LanguageAuto:             cfg.UI.LanguageAuto,
		RegionFormat:             cfg.UI.RegionFormat,
		ShowTrivia:               cfg.UI.ShowTrivia,
		LockWindowSize:           cfg.UI.LockWindowSize,
		HomepagePreset:           cfg.UI.Homepage.Preset,
		HomepageCustomPath:       cfg.UI.Homepage.CustomPath,
		HomepageShowContinue:     cfg.UI.Homepage.ShowContinue,
		HomepageShowRecent:       cfg.UI.Homepage.ShowRecent,
		HomepageShowAnnouncement: cfg.UI.Homepage.ShowAnnouncement,
		HomepageShowUpdate:       cfg.UI.Homepage.ShowUpdate,
		HomepageShowTips:         cfg.UI.Homepage.ShowTips,
		HomepageShowLogs:         cfg.UI.Homepage.ShowLogs,
		HiddenPages:              append([]string(nil), cfg.UI.HiddenPages...),
		MemoryInitialMB:          cfg.Launch.MemoryInitialMB,
		LockMemory:               cfg.Launch.LockMemory,
		CustomInfo:               cfg.Launch.CustomInfo,
		PreLaunchCommand:         cfg.Launch.PreLaunchCommand,
		PreLaunchWait:            cfg.Launch.PreLaunchWait,
		ProcessPriority:          cfg.Launch.EffectiveProcessPriority(),
		IPStack:                  cfg.Launch.EffectiveIPStack(),
		LauncherVisibility:       cfg.Launch.EffectiveLauncherVisibility(),
		WindowTitle:              cfg.Launch.WindowTitle,
		MsAuthFlow:               cfg.Launch.EffectiveMsAuthFlow(),
	}
}

// configSnapshot 返回当前配置的副本，避免与 SetConfig 并发写入竞争。
func (a *App) configSnapshot() config.Launcher {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.Config
}

// SetConfig 是唯一的运行时配置写入口：先原子落盘，再更新内存、主题与 UI 快照，
// 最后发布 config.changed。落盘失败时内存与事件都不变化。
func (a *App) SetConfig(ctx context.Context, cfg config.Launcher) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("app: 保存配置已取消: %w", err)
	}
	if _, err := a.networkClient(cfg); err != nil {
		return fmt.Errorf("app: 网络配置无效: %w", err)
	}
	if newRoot := a.gameRootFor(cfg); newRoot != a.Root {
		if err := os.MkdirAll(newRoot, 0o700); err != nil {
			return fmt.Errorf("app: 创建游戏目录 %s 失败: %w", newRoot, err)
		}
	}
	if err := config.Save(a.DataDir, cfg); err != nil {
		return err
	}
	a.mu.Lock()
	a.Config = cfg
	a.mu.Unlock()
	a.syncLogRetention(cfg.Log)
	if a.Themes != nil {
		// 主题名与明暗模式都可能随配置变更，同步到共享主题表供 UI 与设置复用。
		a.Themes[cfg.Theme.Name] = cfg.Theme
	}

	if a.Theme != nil {
		if err := a.Theme.Set(cfg.Theme); err != nil {
			// 主题切换失败保留旧主题，不阻断配置保存。
			a.Log.Warn("应用主题失败，保留旧主题", "theme", cfg.Theme.Name, log.KeyErr, err)
		}
	}
	if a.UI != nil {
		lang := effectiveLanguage(cfg)
		a.UI.Tr = i18n.New(lang)
		a.UI.Region = effectiveRegion(cfg, lang)
		a.UI.Settings = settingsViewFromConfig(cfg)
	}
	if a.checker != nil {
		a.checker.Configure(cfg.UpdateFeedURL, cfg.UpdateDevFeedURL, cfg.EffectiveUpdateChannel(), cfg.UpdatePublicKey, a.Version)
	}
	a.applyGameRoot(cfg)
	if a.catalog != nil {
		a.catalog.SetDownloadSource(versionSourceFor(cfg))
	}
	if err := a.applyNetworkClients(cfg); err != nil {
		a.Log.Warn("应用网络配置失败", log.KeyErr, err)
	}
	if a.Bus != nil {
		a.Bus.Publish(event.TopicConfigChanged, event.ConfigChanged{
			Language:       cfg.Language,
			Theme:          cfg.Theme.Name,
			DownloadSource: cfg.DownloadSource,
		})
	}
	return nil
}

// ResetConfig 把配置文件恢复为默认值，供 `kusa config reset` 在配置损坏时使用。
// 不经过 App 构造，因此配置无法解析时也能恢复。
func ResetConfig() error {
	osImpl := platform.Current()
	dataDir, err := osImpl.DataDir()
	if err != nil {
		return fmt.Errorf("app: 无法确定数据目录: %w", err)
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("app: 创建数据目录失败: %w", err)
	}
	if err := config.Save(dataDir, config.Default()); err != nil {
		return err
	}
	return nil
}
