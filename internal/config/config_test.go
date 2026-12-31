package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/NoelOrin/kusa/internal/theme"
)

func TestLoadWithoutFileReturnsDefaults(t *testing.T) {
	cfg, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load() 出错: %v", err)
	}
	if cfg.DownloadSource != SourceOfficial {
		t.Fatalf("DownloadSource = %q, want %q", cfg.DownloadSource, SourceOfficial)
	}
	if cfg.MaxConcurrentDownloads != 8 {
		t.Fatalf("MaxConcurrentDownloads = %d, want 8", cfg.MaxConcurrentDownloads)
	}
}

func TestLoadOverridesDefaults(t *testing.T) {
	root := t.TempDir()
	body := `{"downloadSource":"mirror-cn","javaPath":"/opt/java/bin/java","maxConcurrentDownloads":3,"language":"en-US"}`
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load() 出错: %v", err)
	}
	if cfg.DownloadSource != SourceMirrorCN {
		t.Fatalf("DownloadSource = %q", cfg.DownloadSource)
	}
	if cfg.JavaPath != "/opt/java/bin/java" {
		t.Fatalf("JavaPath = %q", cfg.JavaPath)
	}
	if cfg.MaxConcurrentDownloads != 3 {
		t.Fatalf("MaxConcurrentDownloads = %d", cfg.MaxConcurrentDownloads)
	}
}

func TestLoadRejectsUnknownSource(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(`{"downloadSource":"nope"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root); err == nil {
		t.Fatal("未知 downloadSource 应被拒绝")
	}
}

func TestLoadRejectsNonPositiveConcurrency(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(`{"maxConcurrentDownloads":0}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root); err == nil {
		t.Fatal("非正并发数应被拒绝")
	}
}

func TestLoadRejectsMalformedJSON(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, FileName), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root); err == nil {
		t.Fatal("畸形 JSON 应被拒绝")
	}
}

func TestDefaultIncludesExtendedFields(t *testing.T) {
	cfg := Default()
	if !reflect.DeepEqual(cfg.Theme, theme.Launcher()) {
		t.Fatalf("Theme = %+v, want %+v", cfg.Theme, theme.Default())
	}
	if cfg.PreferMojang {
		t.Fatal("PreferMojang 默认为 false")
	}
	if cfg.MaxConnections != 8 {
		t.Fatalf("MaxConnections = %d, want 8", cfg.MaxConnections)
	}
	if cfg.SpeedLimitKBps != 0 {
		t.Fatalf("SpeedLimitKBps = %d, want 0", cfg.SpeedLimitKBps)
	}
	if len(cfg.DownloadMirrors) != 0 {
		t.Fatalf("DownloadMirrors = %v, want 空", cfg.DownloadMirrors)
	}
	if cfg.UpdateFeedURL != "" || cfg.UpdatePublicKey != "" || cfg.AnnouncementURL != "" {
		t.Fatalf("外部依赖字段默认应为空: %+v", cfg)
	}
	if got := cfg.Launch.EffectiveMsAuthFlow(); got != MsAuthFlowDeviceCode {
		t.Fatalf("默认正版验证方式 = %q, want %q", got, MsAuthFlowDeviceCode)
	}
}

func TestLoadExtendedFields(t *testing.T) {
	root := t.TempDir()
	body := `{
		"preferMojang": true,
		"downloadMirrors": ["https://bmclapi2.bangbang93.com", "https://mirror.example.com/mc"],
		"maxConnections": 16,
		"speedLimitKBps": 1024,
		"theme": {"name": "warm", "base": "warm", "mode": "dark"},
		"updateFeedURL": "https://update.example.com/feed.json",
		"updatePublicKey": "-----BEGIN PUBLIC KEY-----\nabc\n-----END PUBLIC KEY-----",
		"announcementURL": "https://update.example.com/announcement.txt",
		"launch": {"msAuthFlow": "authcode"}
	}`
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load() 出错: %v", err)
	}
	if !cfg.PreferMojang || cfg.MaxConnections != 16 || cfg.SpeedLimitKBps != 1024 {
		t.Fatalf("扩展字段未生效: %+v", cfg)
	}
	if len(cfg.DownloadMirrors) != 2 || cfg.DownloadMirrors[0] != "https://bmclapi2.bangbang93.com" {
		t.Fatalf("DownloadMirrors = %v", cfg.DownloadMirrors)
	}
	if cfg.Theme.Name != "warm" || cfg.Theme.Base != theme.BaseWarm || cfg.Theme.Mode != theme.ModeDark {
		t.Fatalf("Theme = %+v", cfg.Theme)
	}
	if cfg.UpdateFeedURL != "https://update.example.com/feed.json" || cfg.UpdatePublicKey == "" {
		t.Fatalf("更新字段未生效: %+v", cfg)
	}
	if cfg.AnnouncementURL != "https://update.example.com/announcement.txt" {
		t.Fatalf("公告字段未生效: %+v", cfg)
	}
	if cfg.Launch.MsAuthFlow != MsAuthFlowAuthCode || cfg.Launch.EffectiveMsAuthFlow() != MsAuthFlowAuthCode {
		t.Fatalf("正版验证方式字段未生效: %+v", cfg.Launch)
	}
}

func TestLoadRejectsInvalidExtendedFields(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"负连接数", `{"maxConnections":-1}`},
		{"负限速", `{"speedLimitKBps":-1}`},
		{"非法镜像 URL", `{"downloadMirrors":["not-a-url"]}`},
		{"镜像非 HTTP", `{"downloadMirrors":["ftp://example.com"]}`},
		{"非法更新源 URL", `{"updateFeedURL":"example.com/feed.json"}`},
		{"非法公告源 URL", `{"announcementURL":"ftp://example.com/announcement.txt"}`},
		{"非法主题", `{"theme":{"name":"bad","brand":"red"}}`},
		{"未知字段", `{"curseForgeAPIKey":"secret"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, FileName), []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(root); err == nil {
				t.Fatal("非法配置应被拒绝")
			}
		})
	}
}

func TestLoadMigratesLegacyThemeString(t *testing.T) {
	root := t.TempDir()
	old := `{"downloadSource":"official","maxConcurrentDownloads":4,"language":"zh-CN","theme":"warm"}`
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load() 出错: %v", err)
	}
	if cfg.Theme.Name != "warm" || cfg.Theme.Base != "" || cfg.Theme.Mode != "" {
		t.Fatalf("迁移后的 Theme = %+v, want {Name:warm}", cfg.Theme)
	}
	backup, err := os.ReadFile(filepath.Join(root, FileName+".bak"))
	if err != nil {
		t.Fatalf("迁移前应写备份: %v", err)
	}
	if string(backup) != old {
		t.Fatalf("备份内容 = %q, want %q", backup, old)
	}
	onDisk, err := os.ReadFile(filepath.Join(root, FileName))
	if err != nil {
		t.Fatal(err)
	}
	var migratedDisk struct {
		Theme theme.Theme `json:"theme"`
	}
	if err := json.Unmarshal(onDisk, &migratedDisk); err != nil {
		t.Fatalf("迁移结果不是合法 JSON: %v", err)
	}
	if migratedDisk.Theme.Name != "warm" {
		t.Fatalf("迁移结果未落盘: %q", onDisk)
	}
}

func TestLoadMigratesEmptyLegacyTheme(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(`{"theme":""}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load() 出错: %v", err)
	}
	if !reflect.DeepEqual(cfg.Theme, theme.Launcher()) {
		t.Fatalf("Theme = %+v, want %+v", cfg.Theme, theme.Default())
	}
}

func TestLoadKeepsCorruptFileUnchanged(t *testing.T) {
	root := t.TempDir()
	broken := `{"theme":{"name":"warm","brand":"red"}}`
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root); err == nil {
		t.Fatal("非法主题应报错而不是重置")
	}
	got, err := os.ReadFile(filepath.Join(root, FileName))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != broken {
		t.Fatalf("坏配置被覆写: %q", got)
	}
}

func TestSaveAtomicRoundTrip(t *testing.T) {
	root := t.TempDir()
	cfg := Default()
	cfg.DownloadMirrors = []string{"https://mirror.example.com"}
	cfg.Theme = theme.Theme{Name: "custom", Base: theme.BaseWarm, Mode: theme.ModeLight}
	cfg.MaxConnections = 4
	cfg.SpeedLimitKBps = 256
	cfg.PreferMojang = true

	if err := Save(root, cfg); err != nil {
		t.Fatalf("Save() 出错: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != FileName {
		t.Fatalf("Save 应只留下 %s，实际 %v", FileName, entries)
	}
	got, err := Load(root)
	if err != nil {
		t.Fatalf("Load() 出错: %v", err)
	}
	if !reflect.DeepEqual(got, cfg) {
		t.Fatalf("roundtrip = %+v, want %+v", got, cfg)
	}
}

func TestSaveRejectsInvalidConfigWithoutWriting(t *testing.T) {
	root := t.TempDir()
	cfg := Default()
	cfg.Theme = theme.Theme{Name: "x", Brand: "not-hex"}
	if err := Save(root, cfg); err == nil {
		t.Fatal("非法配置不应落盘")
	}
	if _, err := os.Stat(filepath.Join(root, FileName)); !os.IsNotExist(err) {
		t.Fatalf("非法配置不应创建文件: %v", err)
	}
}

func TestCustomThemeRoundTrip(t *testing.T) {
	root := t.TempDir()
	cfg := Default()
	cfg.Theme = theme.Theme{
		Name:      "mine",
		Base:      theme.BaseWarm,
		Mode:      theme.ModeDark,
		Brand:     "#123456",
		Overrides: map[string]string{"BgContainer": "#101010", "Purple": "#222222"},
		Appearance: theme.Appearance{
			Background: "bg.png", Opacity: 0.8, Vibrancy: theme.VibrancyGlass, Blur: 8,
		},
	}
	if err := Save(root, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(got.Theme, cfg.Theme) {
		t.Fatalf("自定义主题往返 = %+v, want %+v", got.Theme, cfg.Theme)
	}

	cfg.Theme.Name = "../evil"
	if err := Save(root, cfg); err == nil {
		t.Fatal("非法主题名不应落盘")
	}
}

func TestDefaultIncludesLaunchDefaults(t *testing.T) {
	cfg := Default()
	want := LaunchDefaults{MemoryMode: MemoryModeAuto, MemoryMB: 2048, WindowWidth: 854, WindowHeight: 480}
	if !reflect.DeepEqual(cfg.Launch, want) {
		t.Fatalf("Launch = %+v, want %+v", cfg.Launch, want)
	}
}

func TestLoadWithoutLaunchKeepsDefaultsAndOldConfig(t *testing.T) {
	root := t.TempDir()
	old := `{"downloadSource":"mirror-cn","maxConcurrentDownloads":3,"language":"en-US"}`
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load() 出错: %v", err)
	}
	if cfg.DownloadSource != SourceMirrorCN || cfg.MaxConcurrentDownloads != 3 {
		t.Fatalf("旧字段被破坏: %+v", cfg)
	}
	if !reflect.DeepEqual(cfg.Launch, DefaultLaunch()) {
		t.Fatalf("缺少 launch 时应继承默认值，得到 %+v", cfg.Launch)
	}
	got, err := os.ReadFile(filepath.Join(root, FileName))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != old {
		t.Fatalf("未迁移的旧配置不应被改写: %q", got)
	}
}

func TestLoadLaunchDefaults(t *testing.T) {
	root := t.TempDir()
	body := `{"launch":{"memoryMB":4096,"extraJvm":["-XX:+UseG1GC","-Dfoo=bar"],"extraGame":["--demo"],"windowWidth":1280,"windowHeight":720,"fullscreen":true,"autoJoinServer":"mc.example.com:25566"}}`
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load() 出错: %v", err)
	}
	want := LaunchDefaults{
		MemoryMode: MemoryModeAuto, MemoryMB: 4096, ExtraJVM: []string{"-XX:+UseG1GC", "-Dfoo=bar"}, ExtraGame: []string{"--demo"},
		WindowWidth: 1280, WindowHeight: 720, Fullscreen: true, AutoJoinServer: "mc.example.com:25566",
	}
	if !reflect.DeepEqual(cfg.Launch, want) {
		t.Fatalf("Launch = %+v, want %+v", cfg.Launch, want)
	}
}

func TestLoadLegacyLaunchWithoutMemoryModeDefaultsToAuto(t *testing.T) {
	root := t.TempDir()
	body := `{"launch":{"memoryMB":4096}}`
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("Load() 出错: %v", err)
	}
	if cfg.Launch.MemoryMode != MemoryModeAuto || cfg.Launch.MemoryMB != 4096 {
		t.Fatalf("旧配置应保持自动模式并保留手动值: %+v", cfg.Launch)
	}
}

func TestMemoryModeValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode string
		mb   int
		ok   bool
	}{
		{"自动默认", MemoryModeAuto, 2048, true},
		{"手动合法", MemoryModeManual, 4096, true},
		{"手动下限", MemoryModeManual, MinMemoryMB, true},
		{"手动上限", MemoryModeManual, MaxMemoryMB, true},
		{"手动为0", MemoryModeManual, 0, false},
		{"手动低于下限", MemoryModeManual, MinMemoryMB - 1, false},
		{"手动高于上限", MemoryModeManual, MaxMemoryMB + 1, false},
		{"未知模式", "turbo", 2048, false},
		{"自动允许0档位", MemoryModeAuto, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			cfg.Launch.MemoryMode = tc.mode
			cfg.Launch.MemoryMB = tc.mb
			err := cfg.Validate()
			if (err == nil) != tc.ok {
				t.Fatalf("Validate() err = %v, ok = %v", err, tc.ok)
			}
		})
	}
}

func TestLoadRejectsUnknownMemoryMode(t *testing.T) {
	root := t.TempDir()
	body := `{"launch":{"memoryMode":"turbo"}}`
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root); err == nil {
		t.Fatal("未知内存模式应被拒绝")
	}
}

func TestLoadRejectsInvalidLaunchDefaults(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"负内存", `{"launch":{"memoryMB":-1}}`},
		{"负窗口宽", `{"launch":{"windowWidth":-1,"windowHeight":720}}`},
		{"负窗口高", `{"launch":{"windowWidth":1280,"windowHeight":-1}}`},
		{"只给宽度", `{"launch":{"windowWidth":1280,"windowHeight":0}}`},
		{"只给高度", `{"launch":{"windowWidth":0,"windowHeight":720}}`},
		{"自动进服缺少端口", `{"launch":{"autoJoinServer":"mc.example.com:"}}`},
		{"自动进服端口越界", `{"launch":{"autoJoinServer":"mc.example.com:70000"}}`},
		{"自动进服带协议", `{"launch":{"autoJoinServer":"https://mc.example.com"}}`},
		{"自动进服只有空白", `{"launch":{"autoJoinServer":"   "}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, FileName), []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(root); err == nil {
				t.Fatal("非法 launch 配置应被拒绝")
			}
		})
	}
}

func TestSaveRoundTripLaunchDefaults(t *testing.T) {
	root := t.TempDir()
	cfg := Default()
	cfg.Launch = LaunchDefaults{
		MemoryMode: MemoryModeManual, MemoryMB: 3072, ExtraJVM: []string{"-XX:+UseG1GC"}, ExtraGame: []string{"--demo"},
		WindowWidth: 1024, WindowHeight: 768, Fullscreen: true, AutoJoinServer: "[2001:db8::1]:25567",
	}
	if err := Save(root, cfg); err != nil {
		t.Fatalf("Save() 出错: %v", err)
	}
	got, err := Load(root)
	if err != nil {
		t.Fatalf("Load() 出错: %v", err)
	}
	if !reflect.DeepEqual(got.Launch, cfg.Launch) {
		t.Fatalf("Launch roundtrip = %+v, want %+v", got.Launch, cfg.Launch)
	}
}

func TestLaunchDefaultsAutoJoinServerValidation(t *testing.T) {
	valid := []string{"", "mc.example.com", "mc.example.com:25565", "127.0.0.1:25566", "[::1]:25567"}
	for _, addr := range valid {
		cfg := Default()
		cfg.Launch.AutoJoinServer = addr
		if err := cfg.Validate(); err != nil {
			t.Fatalf("合法地址 %q 被拒绝: %v", addr, err)
		}
	}
	invalid := []string{" ", "http://mc.example.com", "mc.example.com:", "mc.example.com:0", "mc.example.com:65536", "mc.example.com:abc", "bad host", "::1:25565"}
	for _, addr := range invalid {
		cfg := Default()
		cfg.Launch.AutoJoinServer = addr
		if err := cfg.Validate(); err == nil {
			t.Fatalf("非法地址 %q 应被拒绝", addr)
		}
	}
}
