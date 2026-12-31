package app

import (
	"strings"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/ui"
)

// applyExtendedSettings 把扩展的 UI 设置快照合并回配置（不处理主题与网络密码保存）。
func applyExtendedSettings(cfg *config.Launcher, s ui.SettingsView) {
	pick := func(v, fallback string) string {
		if strings.TrimSpace(v) == "" {
			return fallback
		}
		return strings.TrimSpace(v)
	}
	cfg.Manage.VersionSource = pick(s.VersionSource, cfg.Manage.VersionSource)
	cfg.Manage.HTTPProtocol = pick(s.HTTPProtocol, cfg.Manage.HTTPProtocol)
	cfg.Manage.AutoSelectInstance = s.AutoSelectInstance
	cfg.Manage.GameRoot = strings.TrimSpace(s.GameRoot)
	cfg.Manage.AutoInstallDeps = s.AutoInstallDeps
	cfg.Manage.ModManageStyle = pick(s.ModManageStyle, cfg.Manage.ModManageStyle)

	cfg.Network.ProxyMode = pick(s.ProxyMode, cfg.Network.ProxyMode)
	cfg.Network.ProxyURL = strings.TrimSpace(s.ProxyURL)
	cfg.Network.ProxyUsername = strings.TrimSpace(s.ProxyUsername)
	cfg.Network.DoH = s.DoH

	cfg.UI.LanguageAuto = s.LanguageAuto
	cfg.UI.RegionFormat = strings.TrimSpace(s.RegionFormat)
	cfg.UI.ShowTrivia = s.ShowTrivia
	cfg.UI.LockWindowSize = s.LockWindowSize
	cfg.UI.FontFamily = strings.TrimSpace(s.FontFamily)
	cfg.UI.Homepage = config.HomepageSettings{
		Preset:           pick(s.HomepagePreset, cfg.UI.Homepage.Preset),
		CustomPath:       strings.TrimSpace(s.HomepageCustomPath),
		ShowContinue:     s.HomepageShowContinue,
		ShowRecent:       s.HomepageShowRecent,
		ShowAnnouncement: s.HomepageShowAnnouncement,
		ShowUpdate:       s.HomepageShowUpdate,
		ShowTips:         s.HomepageShowTips,
		ShowLogs:         s.HomepageShowLogs,
	}
	cfg.UI.HiddenPages = append([]string(nil), s.HiddenPages...)
	cfg.Log.Debug = s.LogDebug
	cfg.Log.RetainDays = s.LogRetainDays
	cfg.Log.MaxSizeMB = s.LogMaxSizeMB

	cfg.Launch.MemoryInitialMB = s.MemoryInitialMB
	cfg.Launch.LockMemory = s.LockMemory
	cfg.Launch.CustomInfo = strings.TrimSpace(s.CustomInfo)
	cfg.Launch.PreLaunchCommand = strings.TrimSpace(s.PreLaunchCommand)
	cfg.Launch.PreLaunchWait = s.PreLaunchWait
	applyLaunchEnum := func(sv string, dst *string, effective func() string) {
		v := strings.TrimSpace(sv)
		if v == "" {
			return
		}
		// 旧配置字段为空且界面保持默认值时继续留空，保持继承语义；用户显式改动才落盘。
		if *dst == "" && v == effective() {
			return
		}
		*dst = v
	}
	applyLaunchEnum(s.ProcessPriority, &cfg.Launch.ProcessPriority, cfg.Launch.EffectiveProcessPriority)
	applyLaunchEnum(s.IPStack, &cfg.Launch.IPStack, cfg.Launch.EffectiveIPStack)
	applyLaunchEnum(s.LauncherVisibility, &cfg.Launch.LauncherVisibility, cfg.Launch.EffectiveLauncherVisibility)
	applyLaunchEnum(s.MsAuthFlow, &cfg.Launch.MsAuthFlow, cfg.Launch.EffectiveMsAuthFlow)
	cfg.Launch.WindowTitle = strings.TrimSpace(s.WindowTitle)
}
