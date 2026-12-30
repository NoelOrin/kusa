package app

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// settingsViewFromConfig 把配置转成 UI 的只读设置快照。
func settingsViewFromConfig(cfg config.Launcher) ui.SettingsView {
	return ui.SettingsView{
		Language:               cfg.Language,
		ThemeName:              cfg.Theme.Name,
		DownloadSource:         cfg.DownloadSource,
		DownloadMirrors:        append([]string(nil), cfg.DownloadMirrors...),
		AnnouncementURL:        cfg.AnnouncementURL,
		UpdateFeedURL:          cfg.UpdateFeedURL,
		UpdateDevFeedURL:       cfg.UpdateDevFeedURL,
		UpdateChannel:          cfg.EffectiveUpdateChannel(),
		UpdatePublicKey:        cfg.UpdatePublicKey,
		MicrosoftClientID:      cfg.MicrosoftClientID,
		MicrosoftRedirectURI:   cfg.MicrosoftRedirectURI,
		JavaPath:               cfg.JavaPath,
		PreferMojang:           cfg.PreferMojang,
		MaxConcurrentDownloads: cfg.MaxConcurrentDownloads,
		MaxConnections:         cfg.MaxConnections,
		SpeedLimitKBps:         cfg.SpeedLimitKBps,
		DefaultMemoryMB:        cfg.Launch.MemoryMB,
		MemoryMode:             cfg.Launch.EffectiveMemoryMode(),
		ExtraJVM:               strings.Join(cfg.Launch.ExtraJVM, " "),
		ExtraGame:              strings.Join(cfg.Launch.ExtraGame, " "),
		WindowWidth:            cfg.Launch.WindowWidth,
		WindowHeight:           cfg.Launch.WindowHeight,
		Fullscreen:             cfg.Launch.Fullscreen,
		AutoJoinServer:         cfg.Launch.AutoJoinServer,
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
	if err := config.Save(a.DataDir, cfg); err != nil {
		return err
	}
	a.mu.Lock()
	a.Config = cfg
	a.mu.Unlock()
	if a.Themes != nil {
		// 主题名与明暗模式都可能随配置变更，同步到共享主题表供 UI 与设置复用。
		a.Themes[cfg.Theme.Name] = cfg.Theme
	}

	if a.Theme != nil {
		if err := a.Theme.Set(cfg.Theme); err != nil {
			// 主题切换失败保留旧主题，不阻断配置保存。
			a.Log.Warn("应用主题失败，保留旧主题", "theme", cfg.Theme.Name, "err", err)
		}
	}
	if a.UI != nil {
		a.UI.Tr = i18n.New(cfg.Language)
		a.UI.Settings = settingsViewFromConfig(cfg)
	}
	if a.checker != nil {
		a.checker.Configure(cfg.UpdateFeedURL, cfg.UpdateDevFeedURL, cfg.EffectiveUpdateChannel(), cfg.UpdatePublicKey, a.Version)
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
