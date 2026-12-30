package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/store"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func (f *fakeOS) Protect(plaintext []byte) ([]byte, error) {
	return append([]byte(nil), plaintext...), nil
}

func (f *fakeOS) Unprotect(blob []byte) ([]byte, error) {
	return append([]byte(nil), blob...), nil
}

func TestSaveExtendedSettingsRoundTrip(t *testing.T) {
	a, _ := newTestApp(t)
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	view := settingsViewFromConfig(a.Config)
	view.VersionSource = "mirror-cn"
	view.HTTPProtocol = "http2"
	view.AutoSelectInstance = false
	view.AutoInstallDeps = false
	view.ModManageStyle = "title"
	view.GameRoot = filepath.Join(t.TempDir(), "game2")
	view.ProxyMode = "custom"
	view.ProxyURL = "http://127.0.0.1:7890"
	view.ProxyUsername = "u"
	view.ProxyPassword = "proxy-secret"
	view.DoH = true
	view.LanguageAuto = true
	view.RegionFormat = "language"
	view.MaxLogLines = 500
	view.HomepagePreset = "minimal"
	view.HomepageShowRecent = false
	view.HiddenPages = []string{"download.mod"}
	view.MemoryInitialMB = 1024
	view.LockMemory = true
	view.PreLaunchCommand = "echo hi"
	view.PreLaunchWait = true
	view.ProcessPriority = "high"
	view.IPStack = "ipv4"
	view.LauncherVisibility = "hideAndReopen"
	view.WindowTitle = "t {name}"
	if err := a.cmdSaveSettings(ctx, view); err != nil {
		t.Fatalf("cmdSaveSettings: %v", err)
	}
	cfg := a.configSnapshot()
	if cfg.Manage.VersionSource != "mirror-cn" || cfg.Manage.HTTPProtocol != "http2" || cfg.Manage.AutoSelectInstance || cfg.Manage.AutoInstallDeps || cfg.Manage.ModManageStyle != "title" {
		t.Fatalf("Manage 未保存: %+v", cfg.Manage)
	}
	if cfg.Manage.GameRoot != view.GameRoot || a.Root != view.GameRoot {
		t.Fatalf("GameRoot = %q / Root=%q", cfg.Manage.GameRoot, a.Root)
	}
	if _, err := os.Stat(view.GameRoot); err != nil {
		t.Fatalf("游戏目录未创建: %v", err)
	}
	if cfg.Network.ProxyMode != "custom" || cfg.Network.ProxyURL != "http://127.0.0.1:7890" || cfg.Network.ProxyUsername != "u" || !cfg.Network.DoH {
		t.Fatalf("Network 未保存: %+v", cfg.Network)
	}
	secret, err := store.GetSecret(ctx, a.SecretsDir, a.Platform, "proxy.password")
	if err != nil || string(secret) != "proxy-secret" {
		t.Fatalf("代理密码未进 secrets: %q %v", secret, err)
	}
	if !a.UI.Settings.ProxyHasPassword {
		t.Fatal("保存后 ProxyHasPassword 应为 true")
	}
	raw, _ := os.ReadFile(filepath.Join(a.DataDir, config.FileName))
	if string(raw) == "" {
		t.Fatal("配置文件为空")
	}
	if bytesContains(raw, []byte("proxy-secret")) {
		t.Fatal("代理密码不应写入明文配置")
	}
	if !cfg.UI.LanguageAuto || cfg.UI.RegionFormat != "language" || cfg.UI.MaxLogLines != 500 {
		t.Fatalf("UI 未保存: %+v", cfg.UI)
	}
	if cfg.UI.Homepage.Preset != "minimal" || cfg.UI.Homepage.ShowRecent || len(cfg.UI.HiddenPages) != 1 || cfg.UI.HiddenPages[0] != "download.mod" {
		t.Fatalf("主页/隐藏页面未保存: %+v", cfg.UI)
	}
	if cfg.Launch.MemoryInitialMB != 1024 || !cfg.Launch.LockMemory || cfg.Launch.PreLaunchCommand != "echo hi" || !cfg.Launch.PreLaunchWait || cfg.Launch.ProcessPriority != "high" || cfg.Launch.IPStack != "ipv4" || cfg.Launch.LauncherVisibility != "hideAndReopen" || cfg.Launch.WindowTitle != "t {name}" {
		t.Fatalf("Launch 高级项未保存: %+v", cfg.Launch)
	}
}

func bytesContains(haystack, needle []byte) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		match := true
		for j := range needle {
			if haystack[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func TestEffectiveLanguageAndRegion(t *testing.T) {
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "en_US.UTF-8")
	cfg := config.Default()
	cfg.UI.LanguageAuto = true
	if got := effectiveLanguage(cfg); got != i18n.LangEnglish {
		t.Fatalf("en_US 跟随系统语言 = %q", got)
	}
	if got := effectiveRegion(cfg, i18n.LangEnglish); got != i18n.LangEnglish {
		t.Fatalf("en_US 区域 = %q", got)
	}
	t.Setenv("LANG", "zh_CN.UTF-8")
	if got := effectiveLanguage(cfg); got != i18n.LangChinese {
		t.Fatalf("zh_CN 跟随系统语言 = %q", got)
	}
	cfg.UI.LanguageAuto = false
	cfg.Language = i18n.LangEnglish
	if got := effectiveLanguage(cfg); got != i18n.LangEnglish {
		t.Fatalf("关闭跟随系统应使用显式语言 %q", got)
	}
	cfg.UI.RegionFormat = "language"
	if got := effectiveRegion(cfg, i18n.LangChinese); got != i18n.LangChinese {
		t.Fatalf("同步界面语言区域 = %q", got)
	}
	cfg.UI.RegionFormat = "en-US"
	if got := effectiveRegion(cfg, i18n.LangChinese); got != "en-US" {
		t.Fatalf("显式区域 = %q", got)
	}
}

func TestNewAppUsesConfiguredGameRoot(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "kusa")
	custom := filepath.Join(t.TempDir(), "my-game-root")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Manage.GameRoot = custom
	if err := config.Save(dir, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	fake := &fakeOS{dir: dir}
	a, err := newApp(fake, nil, "0.1.0")
	if err != nil {
		t.Fatalf("newApp: %v", err)
	}
	t.Cleanup(func() { _ = a.Close() })
	if a.Root != custom {
		t.Fatalf("Root = %q, want %q", a.Root, custom)
	}
	if _, err := os.Stat(custom); err != nil {
		t.Fatalf("自定义游戏目录未创建: %v", err)
	}
}
