package ui

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/theme"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func testState(page Page) *State {
	s := NewState(i18n.LangChinese)
	s.Page = page
	s.Instances = []InstanceView{
		{Name: "survival", VersionID: "1.20.4", Group: "main", Running: true, Dir: "/games/survival"},
		{Name: "creative", VersionID: "1.21.1", Group: "test"},
	}
	s.SelectedInstance = "survival"
	s.Downloads = ProgressView{Name: "client.jar", Step: "official", Done: 5, Total: 10, SpeedBPS: 128}
	s.Installs = ProgressView{Name: "1.20.4", Step: "library", Done: 2, Total: 5}
	s.RecentLog = []LogLine{{Seq: 1, Instance: "survival", Line: "hello"}, {Seq: 2, Instance: "survival", Line: "world"}}
	s.Crashes = []CrashView{{At: 1700000000, Instance: "survival", Reason: "boom", LogPath: "/logs/crash.log"}}
	s.Servers = []ServerView{{ID: 1, Name: "main", Addr: "localhost:25565", MOTD: "hi", Version: "1.20.4", Online: 1, Max: 20, LatencyMS: 20}}
	s.Settings = SettingsView{
		Language: i18n.LangChinese, ThemeName: "default", DownloadSource: "official", JavaPath: "/usr/bin/java",
		PreferMojang: true, MaxConcurrentDownloads: 4, MaxConnections: 16, SpeedLimitKBps: 2048,
		AutoSelectInstance: true, AutoInstallDeps: true, ModManageStyle: "filename",
		HomepagePreset: "standard", HomepageShowContinue: true, HomepageShowRecent: true,
		HomepageShowAnnouncement: true, HomepageShowUpdate: true, HomepageShowTips: true, HomepageShowLogs: true,
		ShowTrivia: true, ProcessPriority: "normal", IPStack: "default", LauncherVisibility: "keep",
	}
	s.SettingsDraft = draftFromSettings(s.Settings)
	s.settingsSeen = s.Settings
	s.Themes = map[string]theme.Theme{}
	for _, spec := range append([]theme.Theme{theme.Default()}, theme.Presets()...) {
		s.Themes[spec.Name] = spec
	}
	s.Update = UpdateView{Available: true, Version: "0.2.0", URL: "https://example.com", Notes: "notes", PublishedAt: 1700000000}
	s.Download = DownloadDraft{
		VersionID: "1.20.4", LoaderID: "fabric", LoaderVersion: "0.15.11",
		ModpackPath: "/tmp/pack.mrpack",
	}
	s.NewInstance = InstanceDraft{Name: "new", VersionID: "1.20.4"}
	s.ServerDraft = ServerDraft{Name: "second", Addr: "localhost:25566"}
	s.TunnelNetwork = "my-network"
	s.LogFilter = "hello"
	s.LogExportPath = "/tmp/log.txt"
	s.logs.Push(LogLine{Seq: 1, Instance: "survival", Line: "hello"})
	s.logs.Push(LogLine{Seq: 2, Instance: "survival", Line: "world"})
	return s
}

// waitUI 等待异步命令结果回到 UI 帧。
func waitUI(t *testing.T, s *State, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s.drainEvents()
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("等待异步命令超时")
}

func TestAllPagesRenderInBothLanguages(t *testing.T) {
	for _, lang := range []string{i18n.LangChinese, i18n.LangEnglish} {
		for _, page := range AllPages() {
			s := testState(page)
			s.Tr = i18n.New(lang)
			s.Settings.Language = lang
			s.SettingsDraft.Language = lang
			s.settingsSeen = s.Settings
			tt := ui.NewTester(s.View, 850, 500)
			img := tt.Image()
			if img == nil || img.Bounds().Dx() != 850 || img.Bounds().Dy() != 500 {
				t.Fatalf("页面 %v (%s) 渲染结果异常", page, lang)
			}
		}
	}
}

func TestAllPagesRenderWithDefaultThemeManager(t *testing.T) {
	mgr, err := theme.NewManager(theme.Default(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := testState(PageSetupLaunch)
	s.Theme = mgr
	tt := ui.NewTester(s.View, 850, 500)
	if tt.Image() == nil {
		t.Fatal("带主题管理器渲染失败")
	}
}

func TestPagesRenderAndDrainEvents(t *testing.T) {
	s := NewState(i18n.LangChinese)
	s.Page = PageLogs
	s.logs = NewLogRing(2)
	s.drainEvents()
	tt := ui.NewTester(s.View, 850, 500)
	if tt.Image() == nil {
		t.Fatal("空状态渲染失败")
	}
}

func TestEmptyStatesRender(t *testing.T) {
	for _, page := range AllPages() {
		s := NewState(i18n.LangChinese)
		s.Page = page
		tt := ui.NewTester(s.View, 850, 500)
		if tt.Image() == nil {
			t.Fatalf("空状态页面 %v 渲染失败", page)
		}
	}
}

func TestLaunchSelectedInvokesCommandAndRecordsError(t *testing.T) {
	s := NewState(i18n.LangChinese)
	s.SelectedInstance = "survival"
	var got string
	s.Commands.Launch = func(ctx context.Context, instance string) error {
		got = instance
		return nil
	}
	s.launchSelected()
	if got != "survival" {
		t.Fatalf("Launch 参数 = %q", got)
	}
	if s.LastError != "" {
		t.Fatalf("成功时不应有错误: %q", s.LastError)
	}

	// 未选择实例时给出提示，不调用命令。
	called := false
	s.SelectedInstance = ""
	s.Commands.Launch = func(ctx context.Context, instance string) error {
		called = true
		return nil
	}
	s.launchSelected()
	if called {
		t.Fatal("未选择实例时不应调用 Launch")
	}
	if s.LastError != s.tr(i18n.LaunchNotFound) {
		t.Fatalf("LastError = %q", s.LastError)
	}

	// 命令返回错误写入 LastError。
	s.SelectedInstance = "survival"
	s.Commands.Launch = func(ctx context.Context, instance string) error {
		return errors.New("launch failed")
	}
	s.launchSelected()
	if s.LastError != "launch failed" {
		t.Fatalf("LastError = %q", s.LastError)
	}

	// 未注入命令时给出通用提示。
	s.Commands.Launch = nil
	s.launchSelected()
	if s.LastError != s.tr(i18n.ErrorActionUnavailable) {
		t.Fatalf("未注入命令时 LastError = %q", s.LastError)
	}
}

func TestCreateInstanceCommandClearsDraft(t *testing.T) {
	s := NewState(i18n.LangChinese)
	s.NewInstance = InstanceDraft{Name: "new", VersionID: "1.20.4"}
	var name, version string
	s.Commands.CreateInstance = func(ctx context.Context, n, v string) error {
		name, version = n, v
		return nil
	}
	s.createInstance()
	if name != "new" || version != "1.20.4" {
		t.Fatalf("CreateInstance 参数 = %q/%q", name, version)
	}
	if s.NewInstance != (InstanceDraft{}) {
		t.Fatalf("成功后应清空草稿: %+v", s.NewInstance)
	}
	if s.SelectedInstance != "new" {
		t.Fatalf("新建后应选中新实例: %q", s.SelectedInstance)
	}
}

func TestDownloadCommandsUseDraft(t *testing.T) {
	s := testState(PageDownloadInstall)
	var installArgs [3]string
	s.Commands.InstallVersion = func(ctx context.Context, req InstallRequest) error {
		installArgs = [3]string{req.VersionID, req.LoaderID, req.LoaderVersion}
		return nil
	}
	s.installVersion()
	waitUI(t, s, func() bool { return installArgs != [3]string{} })
	if installArgs != [3]string{"1.20.4", "fabric", "0.15.11"} {
		t.Fatalf("InstallVersion 参数 = %v", installArgs)
	}

	s.Page = PageDownloadMod
	s.CompFilesProject = "sodium"
	s.CompFilesSource = "modrinth"
	s.Download.ModpackPath = "/tmp/pack.mrpack"
	var compArgs []string
	s.Commands.InstallComp = func(ctx context.Context, source, projectType, projectID, fileID, instance, gameVersion, loader string) error {
		compArgs = []string{source, projectType, projectID, fileID, instance, gameVersion, loader}
		return nil
	}
	s.installComp(CompFileView{Source: "modrinth", ID: "file-1"}, "mod")
	waitUI(t, s, func() bool { return len(compArgs) > 0 })
	if len(compArgs) != 7 || compArgs[0] != "modrinth" || compArgs[1] != "mod" || compArgs[2] != "sodium" || compArgs[3] != "file-1" || compArgs[4] != "survival" {
		t.Fatalf("DownloadComp 参数 = %v", compArgs)
	}

	var imported string
	s.Commands.ImportModpack = func(ctx context.Context, path string) error {
		imported = path
		return nil
	}
	s.importModpack()
	waitUI(t, s, func() bool { return imported != "" })
	if imported != "/tmp/pack.mrpack" {
		t.Fatalf("ImportModpack 参数 = %q", imported)
	}
}

func TestDownloadFixedLoaderPage(t *testing.T) {
	s := testState(PageDownloadFabric)
	var loader string
	s.Commands.InstallVersion = func(ctx context.Context, req InstallRequest) error {
		loader = req.LoaderID
		return nil
	}
	s.Download.LoaderID = "fabric"
	s.installVersion()
	waitUI(t, s, func() bool { return loader != "" })
	if loader != "fabric" {
		t.Fatalf("安装向导应传递所选加载器，传入 %q", loader)
	}
}

func TestFileChoosersUpdateDrafts(t *testing.T) {
	s := testState(PageDownloadModpack)
	s.Commands.SelectFile = func(ctx context.Context) (string, error) { return "/picked", nil }
	s.chooseModpackFile()
	if s.Download.ModpackPath != "/picked" {
		t.Fatalf("ModpackPath = %q", s.Download.ModpackPath)
	}
	s.chooseLogExportPath()
	if s.LogExportPath != "/picked" {
		t.Fatalf("LogExportPath = %q", s.LogExportPath)
	}
	s.chooseJavaPath()
	if s.SettingsDraft.JavaPath != "/picked" {
		t.Fatalf("JavaPath = %q", s.SettingsDraft.JavaPath)
	}
}

func TestSaveSettingsCommand(t *testing.T) {
	s := testState(PageSetupGameManage)
	s.SettingsDraft.Language = i18n.LangEnglish
	s.SettingsDraft.MaxConnections = 32
	s.SettingsDraft.DefaultMemoryMB = 4096
	s.SettingsDraft.MemoryMode = memory.GlobalModeManual
	s.SettingsDraft.ExtraJVM = "-XX:+UseG1GC -Dfoo=bar"
	s.SettingsDraft.ExtraGame = "--demo"
	s.SettingsDraft.WindowWidth = 1280
	s.SettingsDraft.WindowHeight = 720
	s.SettingsDraft.Fullscreen = true
	s.SettingsDraft.AutoJoinServer = "mc.example.com:25565"
	var saved SettingsView
	s.Commands.SaveSettings = func(ctx context.Context, v SettingsView) error {
		saved = v
		return nil
	}
	s.saveSettings()
	if saved.Language != i18n.LangEnglish || saved.MaxConnections != 32 {
		t.Fatalf("SaveSettings 参数 = %+v", saved)
	}
	if saved.DefaultMemoryMB != 4096 || saved.MemoryMode != memory.GlobalModeManual || saved.ExtraJVM != "-XX:+UseG1GC -Dfoo=bar" || saved.ExtraGame != "--demo" ||
		saved.WindowWidth != 1280 || saved.WindowHeight != 720 || !saved.Fullscreen || saved.AutoJoinServer != "mc.example.com:25565" {
		t.Fatalf("启动默认参数未传入 SaveSettings: %+v", saved)
	}
	if !settingsEqual(s.Settings, saved) {
		t.Fatalf("保存后快照应同步: %+v", s.Settings)
	}
}

func TestToolsCommands(t *testing.T) {
	s := testState(PageMultiplayer)
	var pinged string
	var pingedID int64
	s.Commands.PingServer = func(ctx context.Context, id int64, addr string) (ServerView, error) {
		pinged, pingedID = addr, id
		return ServerView{ID: id, Name: "main", Addr: addr, Online: 3, Max: 20, LatencyMS: 15}, nil
	}
	s.pingServer(1, "localhost:25565")
	if pinged != "localhost:25565" || pingedID != 1 {
		t.Fatalf("PingServer 参数 = %d/%q", pingedID, pinged)
	}
	if s.Servers[0].LatencyMS != 15 || s.Servers[0].Online != 3 {
		t.Fatalf("PingServer 结果未写回: %+v", s.Servers[0])
	}

	var addedName, addedAddr string
	s.Commands.AddServer = func(ctx context.Context, name, addr string) error {
		addedName, addedAddr = name, addr
		return nil
	}
	s.addServer()
	if addedName != "second" || addedAddr != "localhost:25566" {
		t.Fatalf("AddServer 参数 = %q/%q", addedName, addedAddr)
	}
	if s.ServerDraft != (ServerDraft{}) {
		t.Fatalf("成功后应清空服务器草稿: %+v", s.ServerDraft)
	}

	var network string
	s.Commands.StartTunnel = func(ctx context.Context, n string) error {
		network = n
		return nil
	}
	s.startTunnel()
	if network != "my-network" {
		t.Fatalf("StartTunnel 参数 = %q", network)
	}

	cleaned := false
	s.Commands.CleanProcesses = func(ctx context.Context) error {
		cleaned = true
		return nil
	}
	s.cleanProcesses()
	if !cleaned {
		t.Fatal("CleanProcesses 未被调用")
	}
}

func TestLogsAndCrashCommands(t *testing.T) {
	s := testState(PageLogs)
	var exportedPath string
	s.Commands.ExportLogs = func(ctx context.Context, path string) error {
		exportedPath = path
		return nil
	}
	s.exportLogs()
	if exportedPath != "/tmp/log.txt" {
		t.Fatalf("ExportLogs 参数 = %q", exportedPath)
	}

	var revealed string
	s.Commands.RevealPath = func(ctx context.Context, path string) error {
		revealed = path
		return nil
	}
	s.reveal("/logs/crash.log")
	if revealed != "/logs/crash.log" {
		t.Fatalf("RevealPath 参数 = %q", revealed)
	}
	s.openInstanceDir()
	if revealed != "/games/survival" {
		t.Fatalf("打开实例目录路径 = %q", revealed)
	}
}

func TestLogFilter(t *testing.T) {
	s := testState(PageLogs)
	lines := s.filteredLogs()
	if len(lines) != 1 || lines[0].Line != "hello" {
		t.Fatalf("过滤结果 = %+v", lines)
	}
	s.LogFilter = "missing"
	if got := s.filteredLogs(); len(got) != 0 {
		t.Fatalf("不匹配时应为空: %+v", got)
	}
	s.LogFilter = ""
	if got := s.filteredLogs(); len(got) != 2 {
		t.Fatalf("空过滤应显示全部，得到 %d 行", len(got))
	}
}

func TestCrashTimeFormat(t *testing.T) {
	s := NewState(i18n.LangChinese)
	got := s.formatDateTime(time.Unix(1700000000, 0))
	want := time.Unix(1700000000, 0).Format("2006-01-02 15:04:05")
	if got != want {
		t.Fatalf("formatDateTime = %q, want %q", got, want)
	}
	s.Region = "en-US"
	if got := s.formatDateTime(time.Unix(1700000000, 0)); got != time.Unix(1700000000, 0).Format("Jan 2, 2006 15:04:05") {
		t.Fatalf("en-US formatDateTime = %q", got)
	}
}

func TestTitleBarRendersMacAndWindowsChrome(t *testing.T) {
	old := isDarwin
	defer func() { isDarwin = old }()
	for _, darwin := range []bool{true, false} {
		isDarwin = darwin
		s := testState(PageLaunch)
		if s.Page != PageLaunch {
			t.Fatal("状态未初始化")
		}
		tt := ui.NewTester(s.View, 850, 500)
		if img := tt.Image(); img == nil || img.Bounds().Dx() != 850 || img.Bounds().Dy() != 500 {
			t.Fatalf("isDarwin=%v 标题栏无头渲染失败", darwin)
		}
	}
}

func TestThemeOptionsOrderAndLabels(t *testing.T) {
	s := testState(PageSetupUI)
	want := []string{"kusa", "shu", "ai", "matcha", "yamabuki", "fuji", "sakura", "sumi", "tokiwa", "default"}
	got := s.themeOptions()
	if len(got) != len(want) {
		t.Fatalf("themeOptions = %d 项，want %d", len(got), len(want))
	}
	for i, name := range want {
		if got[i].Name != name {
			t.Fatalf("themeOptions[%d] = %q，want %q", i, got[i].Name, name)
		}
	}
	if s.themeLabel("kusa") != "草" || s.themeLabel("shu") != "朱" || s.themeLabel("ai") != "藍" || s.themeLabel("default") != "中性（跟随系统）" {
		t.Fatalf("内置色板文案错误: %q/%q/%q/%q", s.themeLabel("kusa"), s.themeLabel("shu"), s.themeLabel("ai"), s.themeLabel("default"))
	}
	s.Themes["custom"] = theme.Theme{Name: "custom", Brand: "#123456"}
	got = s.themeOptions()
	if got[len(got)-1].Name != "custom" {
		t.Fatalf("自定义主题应排在最后: %+v", got)
	}
	s.Tr = i18n.New(i18n.LangEnglish)
	if s.themeLabel("kusa") != "Kusa" || s.themeLabel("shu") != "Shu" || s.themeLabel("custom") != "custom" {
		t.Fatalf("英文主题文案错误: %q/%q/%q", s.themeLabel("kusa"), s.themeLabel("shu"), s.themeLabel("custom"))
	}
}

func TestThemeChipsSelectPaletteHeadless(t *testing.T) {
	s := testState(PageSetupUI)
	s.Settings.ThemeName = "shu"
	s.SettingsDraft.ThemeName = "shu"
	if err := ui.NewTester(s.View, 1000, 700).Click("藍"); err != nil {
		t.Fatalf("点击藍失败: %v", err)
	}
	if s.SettingsDraft.ThemeName != "ai" {
		t.Fatalf("点击后 ThemeName = %q，want ai", s.SettingsDraft.ThemeName)
	}
	if s.Settings.ThemeName != "shu" {
		t.Fatalf("保存前不应改已生效主题: %q", s.Settings.ThemeName)
	}
	if s.ThemeEditor.Brand != "#1f5876" || theme.IsBuiltinName(s.ThemeEditor.Name) {
		t.Fatalf("点击色板后编辑器应以其为起点且使用新名称: %+v", s.ThemeEditor)
	}
}

func TestUpdatePageRendersAllCheckStates(t *testing.T) {
	for _, lang := range []string{i18n.LangChinese, i18n.LangEnglish} {
		for _, state := range []struct {
			name string
			set  func(*State)
		}{
			{"idle", func(s *State) {}},
			{"checking", func(s *State) { s.UpdateChecking = true }},
			{"no-update", func(s *State) { s.UpdateChecked = true; s.Update = UpdateView{} }},
			{"available", func(s *State) { s.Update = testState(PageSetupUpdate).Update }},
			{"error", func(s *State) { s.UpdateCheckErr = "offline" }},
			{"applying-download", func(s *State) {
				s.UpdateApply = UpdateApplyView{Active: true, Stage: event.UpdateStageDownloading, Done: 3, Total: 10}
			}},
			{"applying-verify", func(s *State) {
				s.UpdateApply = UpdateApplyView{Active: true, Stage: event.UpdateStageVerifying}
			}},
			{"applying-install", func(s *State) {
				s.UpdateApply = UpdateApplyView{Active: true, Stage: event.UpdateStageInstalling}
			}},
			{"ready", func(s *State) { s.UpdateApply = UpdateApplyView{Ready: true} }},
			{"apply-failed", func(s *State) { s.UpdateApply = UpdateApplyView{Err: "checksum mismatch"} }},
		} {
			s := testState(PageSetupUpdate)
			s.Tr = i18n.New(lang)
			state.set(s)
			if img := ui.NewTester(s.View, 850, 500).Image(); img == nil {
				t.Fatalf("更新页 %s/%s 渲染失败", lang, state.name)
			}
		}
	}
}

func TestAccountSkinPanelRendersAccountTypes(t *testing.T) {
	for _, method := range []string{"microsoft", "yggdrasil", "offline"} {
		for _, lang := range []string{i18n.LangChinese, i18n.LangEnglish} {
			s := testState(PageAccounts)
			s.Tr = i18n.New(lang)
			s.Accounts = []AccountView{{ID: "acc-1", Method: method, Username: "Steve", UUID: "uuid-1"}}
			s.skinFor = "acc-1"
			s.AccountSkin = AccountSkinView{PlayerName: "Steve", UUID: "uuid-1", TextureURL: "https://textures.example/skin.png", Model: "slim"}
			s.AccountSkinDraft.Model = "slim"
			if img := ui.NewTester(s.View, 850, 800).Image(); img == nil {
				t.Fatalf("账号皮肤卡 %s/%s 渲染失败", method, lang)
			}
		}
	}
}

func TestTasksPageRendersCancelAndRetryButtons(t *testing.T) {
	for _, lang := range []string{i18n.LangChinese, i18n.LangEnglish} {
		s := testState(PageTasks)
		s.Tr = i18n.New(lang)
		s.Tasks = TaskSnapshotView{Tasks: []TaskView{
			{ID: 1, Name: "run", Status: "running", Step: "下载", CanCancel: true},
			{ID: 2, Name: "fail", Status: "failed", CanRetry: true},
			{ID: 3, Name: "canceled", Status: "canceled", CanRetry: true},
		}}
		if img := ui.NewTester(s.View, 850, 500).Image(); img == nil {
			t.Fatalf("任务页 (%s) 渲染失败", lang)
		}
	}
}

func TestMultiplayerPageShowsDevelopingPlaceholder(t *testing.T) {
	for _, lang := range []string{i18n.LangChinese, i18n.LangEnglish} {
		s := testState(PageMultiplayer)
		s.Tr = i18n.New(lang)
		tester := ui.NewTester(s.View, 850, 500)
		if tester.Image() == nil {
			t.Fatalf("联机页 %s 渲染失败", lang)
		}
		want := i18n.New(lang).T(i18n.MultiplayerDeveloping)
		if _, ok := tester.Find(want); !ok {
			t.Fatalf("联机页 %s 未显示占位文案 %q", lang, want)
		}
	}
}
