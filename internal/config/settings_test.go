package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultsIncludeExtendedSettings(t *testing.T) {
	cfg := Default()
	if cfg.Manage.VersionSource != SourceOfficial || cfg.Manage.HTTPProtocol != "auto" || !cfg.Manage.AutoInstallDeps {
		t.Fatalf("Manage 默认值不完整: %+v", cfg.Manage)
	}
	if !cfg.Manage.AutoSelectInstance || cfg.Manage.ModManageStyle != "filename" {
		t.Fatalf("Manage 默认值不完整: %+v", cfg.Manage)
	}
	if cfg.Network.ProxyMode != "system" {
		t.Fatalf("Network 默认代理模式 = %q, want system", cfg.Network.ProxyMode)
	}
	if cfg.UI.MaxLogLines != 1000 {
		t.Fatalf("UI 默认值不完整: %+v", cfg.UI)
	}
	if !cfg.UI.Homepage.ShowContinue || cfg.UI.Homepage.Preset != "standard" {
		t.Fatalf("主页默认值不完整: %+v", cfg.UI.Homepage)
	}
	if cfg.Launch.EffectiveProcessPriority() != "normal" || cfg.Launch.EffectiveIPStack() != "default" || cfg.Launch.EffectiveLauncherVisibility() != "keep" {
		t.Fatalf("Launch 高级默认值不完整: %+v", cfg.Launch)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("默认配置应通过校验: %v", err)
	}
}

func TestExtendedSettingsValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Launcher)
	}{
		{"bad version source", func(c *Launcher) { c.Manage.VersionSource = "nope" }},
		{"bad http protocol", func(c *Launcher) { c.Manage.HTTPProtocol = "http3" }},
		{"bad mod manage style", func(c *Launcher) { c.Manage.ModManageStyle = "nope" }},
		{"bad proxy mode", func(c *Launcher) { c.Network.ProxyMode = "nope" }},
		{"custom proxy missing url", func(c *Launcher) { c.Network.ProxyMode = "custom" }},
		{"custom proxy bad scheme", func(c *Launcher) { c.Network.ProxyMode = "custom"; c.Network.ProxyURL = "ftp://127.0.0.1:21" }},
		{"bad region format", func(c *Launcher) { c.UI.RegionFormat = "not a locale!!" }},
		{"bad homepage preset", func(c *Launcher) { c.UI.Homepage.Preset = "nope" }},
		{"negative max log lines", func(c *Launcher) { c.UI.MaxLogLines = -1 }},
		{"bad memory initial", func(c *Launcher) { c.Launch.MemoryInitialMB = 7 }},
		{"bad priority", func(c *Launcher) { c.Launch.ProcessPriority = "ultra" }},
		{"bad ip stack", func(c *Launcher) { c.Launch.IPStack = "ipv9" }},
		{"bad visibility", func(c *Launcher) { c.Launch.LauncherVisibility = "explode" }},
		{"initial memory over max", func(c *Launcher) { c.Launch.MemoryInitialMB = MaxMemoryMB + 1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			tc.mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatalf("期望校验失败，但通过了: %+v", cfg)
			}
		})
	}
}

func TestExtendedSettingsRoundTripAndLoad(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	cfg.Network = NetworkSettings{ProxyMode: "custom", ProxyURL: "http://127.0.0.1:8080", ProxyUsername: "u", DoH: true}
	cfg.UI.MaxLogLines = 0
	cfg.UI.RegionFormat = "zh-CN"
	cfg.UI.LanguageAuto = true
	cfg.UI.Homepage.Preset = "custom"
	cfg.UI.Homepage.CustomPath = "/tmp/home.md"
	cfg.UI.Homepage.ShowRecent = false
	cfg.UI.HiddenPages = []string{"download-mod"}
	cfg.Manage.GameRoot = "/tmp/game-root"
	cfg.Manage.AutoInstallDeps = false
	cfg.Launch.ProcessPriority = "high"
	cfg.Launch.MemoryInitialMB = 512
	cfg.Launch.LockMemory = true
	cfg.Launch.PreLaunchCommand = "echo hi"
	cfg.Launch.PreLaunchWait = true
	cfg.Launch.LauncherVisibility = "hideAndReopen"
	cfg.Launch.DisableCrashAnalysis = true
	if err := Save(dir, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Network.ProxyURL != "http://127.0.0.1:8080" || got.UI.MaxLogLines != 0 || got.UI.Homepage.CustomPath != "/tmp/home.md" {
		t.Fatalf("Load 未保留扩展字段: %+v / %+v", got.Network, got.UI)
	}
	if len(got.UI.HiddenPages) != 1 || got.Manage.GameRoot != "/tmp/game-root" || got.Launch.ProcessPriority != "high" || !got.Launch.LockMemory {
		t.Fatalf("Load 未保留扩展字段: %+v / %+v", got.UI, got.Launch)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, FileName))
	if strings.Contains(string(raw), "ProxyPassword") {
		t.Fatal("配置中不应出现代理密码字段")
	}
}

func TestProxyURLValidation(t *testing.T) {
	for _, valid := range []string{"http://127.0.0.1:8080", "https://proxy.example:443", "socks5://127.0.0.1:1080"} {
		cfg := Default()
		cfg.Network.ProxyMode = "custom"
		cfg.Network.ProxyURL = valid
		if err := cfg.Validate(); err != nil {
			t.Fatalf("%s 应合法: %v", valid, err)
		}
	}
}
