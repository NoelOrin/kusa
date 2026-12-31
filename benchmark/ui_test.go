package benchmark

import (
	"fmt"
	"testing"
	"time"

	myui "github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/theme"
	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

const (
	uiBenchWidth   = 1280
	uiBenchHeight  = 720
	uiBenchLogRows = 512
)

// newUIBenchState 构造贴近真实使用量的界面快照，覆盖启动页、下载、实例、日志与设置等主要页面。
func newUIBenchState(b testing.TB, page ui.Page) *ui.State {
	b.Helper()
	s := ui.NewState(i18n.LangChinese)
	s.Page = page
	s.AccountName = "Steve"
	s.ActiveAccountID = "acc-bench"
	s.Accounts = []ui.AccountView{{
		ID: "acc-bench", Method: "offline", Username: "Steve",
		UUID: "00000000-0000-0000-0000-000000000000",
	}}
	s.SelectedInstance = "instance-00"
	s.Settings = uiBenchSettings()
	s.Themes = map[string]theme.Theme{}
	for _, spec := range append([]theme.Theme{theme.Default()}, theme.Presets()...) {
		s.Themes[spec.Name] = spec
	}
	mgr, err := theme.NewManager(theme.Default(), b.TempDir())
	if err != nil {
		b.Fatalf("创建主题管理器失败: %v", err)
	}
	s.Theme = mgr
	s.SystemMemory = ui.MemoryInfoView{TotalBytes: 32 << 30, AvailableBytes: 16 << 30}
	s.InstanceCategories = []string{"survival", "modded", "creative", "testing"}
	s.MinecraftVersions = uiBenchVersions()
	s.Instances = uiBenchInstances(s.MinecraftVersions)
	s.Downloads = ui.ProgressView{Name: "client.jar", Step: "official", Done: 5, Total: 10, SpeedBPS: 128}
	s.Installs = ui.ProgressView{Name: "1.20.4", Step: "library", Done: 2, Total: 5}
	s.RecentLog = uiBenchLogs()
	s.Crashes = uiBenchCrashes()
	s.Servers = uiBenchServers()
	s.Update = ui.UpdateView{
		Available: true, Version: "0.2.0", URL: "https://example.invalid/kusa",
		Notes: "性能与界面改进", PublishedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Unix(),
	}
	s.Announcement = "欢迎使用 kusa 启动器，这是用于界面性能基准的公告文本。"
	s.Download = ui.DownloadDraft{VersionID: "1.20.4", LoaderID: "fabric", LoaderVersion: "0.15.11"}
	s.NewInstance = ui.InstanceDraft{Name: "new-instance", VersionID: "1.20.4"}
	s.ServerDraft = ui.ServerDraft{Name: "new-server", Addr: "localhost:25565"}
	s.TunnelNetwork = "bench-network"
	s.LogFilter = ""
	s.LogExportPath = "/games/kusa/logs/latest.log"
	s.Sessions = []ui.SessionView{{Instance: "instance-00", PID: 4242, State: "running", StartedAt: 1700000000000}}
	s.LaunchStages = map[string]string{"instance-00": "ready"}
	s.CompSource = "modrinth"
	s.CompSort = "downloads"
	s.CompSearch = "performance"
	s.CompResultsPage = ui.PageDownloadMod
	s.CompTotal = 120
	s.CompPage = 1
	s.CompResults = uiBenchCompResults()
	s.CompFavorites = append([]ui.CompProjectView(nil), s.CompResults[:8]...)
	for i := range s.CompFavorites {
		s.CompFavorites[i].Favorite = true
	}
	return s
}

func uiBenchSettings() ui.SettingsView {
	return ui.SettingsView{
		Language:                 i18n.LangChinese,
		ThemeName:                "default",
		DownloadSource:           "official",
		DownloadMirrors:          []string{"https://bmclapi2.bangbang93.com"},
		JavaPath:                 "/usr/bin/java",
		PreferMojang:             true,
		MaxConcurrentDownloads:   6,
		MaxConnections:           32,
		SpeedLimitKBps:           2048,
		MaxLogLines:              1000,
		LogRetainDays:            14,
		LogMaxSizeMB:             50,
		VersionSource:            "official",
		HTTPProtocol:             "http1",
		AutoSelectInstance:       true,
		GameRoot:                 "/games/kusa",
		AutoInstallDeps:          true,
		ModManageStyle:           "filename",
		LanguageAuto:             false,
		ShowTrivia:               true,
		LockWindowSize:           false,
		HomepagePreset:           "standard",
		HomepageShowContinue:     true,
		HomepageShowRecent:       true,
		HomepageShowAnnouncement: true,
		HomepageShowUpdate:       true,
		HomepageShowTips:         true,
		HomepageShowLogs:         true,
		DefaultMemoryMB:          4096,
		MemoryMode:               "auto",
		WindowWidth:              1280,
		WindowHeight:             720,
		ProcessPriority:          "normal",
		IPStack:                  "default",
		LauncherVisibility:       "keep",
	}
}

// uiBenchVersions 生成 240 个版本（正式版、快照、远古版），覆盖版本分类与缓存排序路径。
func uiBenchVersions() []ui.VersionOptionView {
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	out := make([]ui.VersionOptionView, 0, 240)
	for i := 0; i < 240; i++ {
		var typ, id string
		switch {
		case i < 120:
			typ = "release"
			id = fmt.Sprintf("1.%d.%d", 20-i/10, 10-i%10)
		case i < 200:
			typ = "snapshot"
			id = fmt.Sprintf("25w%02d%c", i%50+1, 'a'+rune(i/50))
		case i < 220:
			typ = "old_beta"
			id = fmt.Sprintf("b1.%d.%d", i-200, 2)
		default:
			typ = "old_alpha"
			id = fmt.Sprintf("a1.2.%d", i-220)
		}
		release := base.Add(-time.Duration(i) * 36 * time.Hour)
		out = append(out, ui.VersionOptionView{
			ID: id, Type: typ, ReleaseTime: release.Format(time.RFC3339),
			URL: "https://example.invalid/versions/" + id + ".json",
		})
	}
	return out
}

func uiBenchInstances(versions []ui.VersionOptionView) []ui.InstanceView {
	groups := []string{"survival", "modded", "creative", "testing"}
	loaders := []string{"", "fabric", "forge", "neoforge"}
	out := make([]ui.InstanceView, 0, 60)
	for i := 0; i < 60; i++ {
		v := versions[i%len(versions)]
		out = append(out, ui.InstanceView{
			Name:         fmt.Sprintf("instance-%02d", i),
			VersionID:    v.ID,
			GameVersion:  v.ID,
			LoaderID:     loaders[i%len(loaders)],
			Group:        groups[i%len(groups)],
			Favorite:     i%11 == 0,
			Hidden:       i == 59,
			Running:      i == 0 || i == 17,
			Dir:          fmt.Sprintf("/games/kusa/instances/instance-%02d", i),
			ModsDir:      fmt.Sprintf("/games/kusa/instances/instance-%02d/mods", i),
			SavesDir:     fmt.Sprintf("/games/kusa/instances/instance-%02d/saves", i),
			Isolated:     i%2 == 0,
			MemoryMode:   "follow",
			ModCount:     (i % 9) * 7,
			ModKind:      "modded",
			JavaPath:     "",
			ExtraJVM:     "-XX:+UseG1GC",
			ExtraGame:    "",
			CustomInfo:   fmt.Sprintf("benchmark instance %02d", i),
			WindowWidth:  0,
			WindowHeight: 0,
			Fullscreen:   "inherit",
			LockMemory:   "inherit",
		})
	}
	return out
}

func uiBenchLogs() []ui.LogLine {
	levels := []string{"INFO", "INFO", "WARN", "INFO", "DEBUG", "INFO", "INFO", "ERROR", "INFO", "INFO"}
	instances := []string{"instance-00", "instance-01"}
	out := make([]ui.LogLine, 0, uiBenchLogRows)
	for i := 0; i < uiBenchLogRows; i++ {
		level := levels[i%len(levels)]
		out = append(out, ui.LogLine{
			Seq:      uint64(i + 1),
			Instance: instances[i%len(instances)],
			Level:    level,
			Line: fmt.Sprintf("[12:%02d:%02d] [Render thread/%s]: benchmark log line %04d chunk=%d",
				(i/60)%60, i%60, level, i, i%17),
		})
	}
	return out
}

func uiBenchCrashes() []ui.CrashView {
	return []ui.CrashView{
		{
			At: 1700000000, Instance: "instance-00", Reason: "java.lang.OutOfMemoryError: Java heap space",
			Cause: "out_of_memory", Evidence: []string{"java.lang.OutOfMemoryError: Java heap space"},
			LogPath: "/games/kusa/instances/instance-00/logs/latest.log",
		},
		{
			At: 1700003600, Instance: "instance-01", Reason: "exit code 1",
			Cause: "mod_conflict", Evidence: []string{"Missing dependency: fabric-api"},
			LogPath: "/games/kusa/instances/instance-01/logs/latest.log",
		},
	}
}

func uiBenchServers() []ui.ServerView {
	out := make([]ui.ServerView, 0, 12)
	for i := 0; i < 12; i++ {
		out = append(out, ui.ServerView{
			ID:        int64(i + 1),
			Name:      fmt.Sprintf("server-%02d", i),
			Addr:      fmt.Sprintf("play%d.example.net:25565", i),
			MOTD:      "A Minecraft Server · 生存 / 建筑 / 小游戏",
			Version:   "1.20.4",
			Online:    4 + i,
			Max:       20,
			LatencyMS: int64(18 + i*3),
		})
	}
	return out
}

func uiBenchCompResults() []ui.CompProjectView {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Unix()
	out := make([]ui.CompProjectView, 0, 30)
	for i := 0; i < 30; i++ {
		out = append(out, ui.CompProjectView{
			Source:      "modrinth",
			ID:          fmt.Sprintf("bench-mod-%02d", i),
			ProjectType: "mod",
			Slug:        fmt.Sprintf("bench-mod-%02d", i),
			Title:       fmt.Sprintf("Benchmark Optimization Mod %02d", i),
			Summary:     "Improves rendering and tick performance for large modpacks in the launcher benchmark fixture.",
			Categories:  []string{"optimization", "utility"},
			Downloads:   int64(120000 - i*3100),
			UpdatedAt:   base - int64(i)*3600,
			Favorite:    i < 8,
		})
	}
	return out
}

// runUIFrameBench 在无头软件渲染器中逐帧渲染界面并统计每帧的耗时与分配。
func runUIFrameBench(b *testing.B, s *ui.State, beforeFrame func(i int)) {
	b.Helper()
	views := 0
	view := func(c *myui.Context) {
		views++
		s.View(c)
	}
	tt := myui.NewTesterWith(view, uiBenchWidth, uiBenchHeight, myui.TesterOptions{
		Preferences: myui.Preferences{ReduceMotion: true},
	})
	if img := tt.Image(); img == nil || img.Bounds().Dx() != uiBenchWidth || img.Bounds().Dy() != uiBenchHeight {
		b.Fatal("首帧渲染结果异常")
	}
	b.ReportAllocs()
	views = 0
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if beforeFrame != nil {
			beforeFrame(i)
		}
		tt.Frame()
	}
	b.StopTimer()
	if img := tt.Image(); img == nil {
		b.Fatal("末帧渲染结果为空")
	}
	b.ReportMetric(float64(views)/float64(b.N), "views/op")
}

// BenchmarkUIFrame 测量主要页面在贴近真实数据规模下的整帧渲染开销（视图构建 + 布局 + 绘制 + 软件光栅化）。
func BenchmarkUIFrame(b *testing.B) {
	cases := []struct {
		name string
		page ui.Page
	}{
		{"launch", ui.PageLaunch},
		{"download_versions", ui.PageDownloadInstall},
		{"community_search", ui.PageDownloadMod},
		{"instances", ui.PageInstances},
		{"logs", ui.PageLogs},
		{"settings", ui.PageSetupUI},
		{"multiplayer", ui.PageMultiplayer},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			s := newUIBenchState(b, tc.page)
			runUIFrameBench(b, s, nil)
		})
	}
}

// BenchmarkUIFrameUpdate 测量界面状态变化后重绘一帧的开销，覆盖进度刷新、实例搜索输入与日志过滤输入。
func BenchmarkUIFrameUpdate(b *testing.B) {
	b.Run("progress", func(b *testing.B) {
		s := newUIBenchState(b, ui.PageLaunch)
		runUIFrameBench(b, s, func(i int) {
			s.Downloads.Done = int64(i % 10)
			s.Downloads.SpeedBPS = float64(128 + i%256)
		})
	})
	b.Run("instances_search", func(b *testing.B) {
		s := newUIBenchState(b, ui.PageInstances)
		// 两个查询匹配到的实例数量一致，避免列表高度骤变触发 MyGo 过渡动画导致每帧多轮 settle。
		queries := []string{"survival", "surviva"}
		runUIFrameBench(b, s, func(i int) {
			s.InstanceSearch = queries[i%len(queries)]
		})
	})
	b.Run("logs_filter", func(b *testing.B) {
		s := newUIBenchState(b, ui.PageLogs)
		queries := []string{"", "W", "WA", "WARN", "ERR", "ERROR", "Render", "instance-01", "chunk=3", ""}
		runUIFrameBench(b, s, func(i int) {
			s.LogFilter = queries[i%len(queries)]
		})
	})
}

// BenchmarkLogRing 覆盖实时日志缓冲的写入与快照读取（日志页与事件接收路径的公共数据结构）。
func BenchmarkLogRing(b *testing.B) {
	lines := uiBenchLogs()
	b.Run("push", func(b *testing.B) {
		ring := ui.NewLogRing(1024)
		for i := 0; i < 2048; i++ {
			ring.Push(lines[i%len(lines)])
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			ring.Push(lines[i%len(lines)])
		}
	})
	b.Run("lines", func(b *testing.B) {
		ring := ui.NewLogRing(1024)
		for i := 0; i < 1024; i++ {
			ring.Push(lines[i%len(lines)])
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			sink = ring.Lines()
		}
	})
}

var sink any
