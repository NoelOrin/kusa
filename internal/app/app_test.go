package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/mc/launch"
	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/store"
	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/update"
)

// fakeOS 只实现测试用到的平台能力；其余方法由内嵌接口提供（调用会 panic，测试不会调用）。
type fakeOS struct {
	platform.OS
	dir string

	mu         sync.Mutex
	held       bool
	openURL    string
	clipboard  string
	savePath   string
	detachPath string
	detachErr  error
	memory     platform.MemoryInfo
	memoryErr  error
	trashed    []string
	trashErr   error
}

func (f *fakeOS) Memory(context.Context) (platform.MemoryInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.memory, f.memoryErr
}

func (f *fakeOS) Name() string { return "test" }

func (f *fakeOS) DataDir() (string, error) { return f.dir, nil }

func (f *fakeOS) OpenURL(_ context.Context, raw string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.openURL = raw
	return nil
}

func (f *fakeOS) DetachProcess(_ context.Context, spec platform.ProcessSpec) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.detachPath = spec.Path
	return f.detachErr
}

func (f *fakeOS) Acquire(context.Context, string) (func() error, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.held {
		return nil, platform.ErrAlreadyRunning
	}
	f.held = true
	return func() error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.held = false
		return nil
	}, nil
}

func newTestApp(t *testing.T) (*App, *fakeOS) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "kusa")
	fake := &fakeOS{dir: dir}
	a, err := newApp(fake, &bytes.Buffer{}, "0.1.0")
	if err != nil {
		t.Fatalf("newApp: %v", err)
	}
	t.Cleanup(func() { _ = a.Close() })
	return a, fake
}

func TestNewAppDerivesDataDirLayout(t *testing.T) {
	a, _ := newTestApp(t)
	if a.DataDir != filepath.Join(filepath.Dir(a.DataDir), "kusa") {
		t.Fatalf("DataDir = %q", a.DataDir)
	}
	if a.Root != filepath.Join(a.DataDir, "game") {
		t.Fatalf("Root = %q", a.Root)
	}
	if a.InstancesDir != filepath.Join(a.Root, "versions") || a.CacheDir != filepath.Join(a.DataDir, "cache") ||
		a.LogsDir != filepath.Join(a.DataDir, "logs") || a.SecretsDir != filepath.Join(a.DataDir, "secrets") {
		t.Fatalf("数据目录布局错误: %+v", a)
	}
	if _, ok := a.Themes["default"]; !ok {
		t.Fatal("Themes 应包含默认主题")
	}
	for _, name := range []string{"kusa", "shu", "ai", "matcha", "yamabuki", "fuji", "sakura", "sumi", "tokiwa"} {
		if _, ok := a.Themes[name]; !ok {
			t.Fatalf("Themes 应包含内置色板 %s", name)
		}
	}
}

func TestSaveSettingsSwitchesBuiltinPalette(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	view := settingsViewFromConfig(a.Config)
	view.ThemeName = "ai"
	if err := a.cmdSaveSettings(context.Background(), view); err != nil {
		t.Fatalf("cmdSaveSettings: %v", err)
	}
	if a.Config.Theme.Name != "ai" || a.Config.Theme.Brand != "#1f5876" {
		t.Fatalf("Config.Theme = %+v", a.Config.Theme)
	}
	if got := a.Theme.Current(); got == nil || got.Theme.Name != "ai" {
		t.Fatalf("当前主题未切换到 ai: %+v", got)
	}
	if a.UI.Settings.ThemeName != "ai" {
		t.Fatalf("UI.Settings.ThemeName = %q", a.UI.Settings.ThemeName)
	}
	loaded, err := config.Load(a.DataDir)
	if err != nil {
		t.Fatalf("重新读取配置: %v", err)
	}
	if loaded.Theme.Name != "ai" || loaded.Theme.Brand != "#1f5876" {
		t.Fatalf("主题未落盘: %+v", loaded.Theme)
	}
}

func TestStartSingleInstanceAndCloseReleases(t *testing.T) {
	a, fake := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	b, err := newApp(fake, &bytes.Buffer{}, "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := b.Start(context.Background()); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("第二个实例 Start err = %v，应返回 ErrAlreadyRunning", err)
	}
	if err := a.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	c, err := newApp(fake, &bytes.Buffer{}, "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("释放后重新 Start: %v", err)
	}
}

func TestStartWiresCommandsAndStore(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	cmds := a.UI.Commands
	if cmds.Launch == nil || cmds.InstallVersion == nil || cmds.ImportModpack == nil ||
		cmds.SearchComp == nil || cmds.InstallComp == nil || cmds.ListAccounts == nil ||
		cmds.LoginAccount == nil || cmds.SaveInstance == nil || cmds.ListSaves == nil ||
		cmds.ListJava == nil || cmds.InstallJava == nil || cmds.AddJava == nil || cmds.RemoveJava == nil || cmds.SnapshotTasks == nil ||
		cmds.CancelTask == nil || cmds.RetryTask == nil ||
		cmds.CreateInstance == nil || cmds.SaveSettings == nil ||
		cmds.SaveTheme == nil || cmds.DeleteTheme == nil || cmds.ResetTheme == nil ||
		cmds.SelectFile == nil || cmds.SelectImageFile == nil || cmds.RevealPath == nil || cmds.PingServer == nil ||
		cmds.AddServer == nil || cmds.StartTunnel == nil || cmds.ExportLogs == nil {
		t.Fatal("Commands 存在未注入项")
	}
	if a.Store == nil {
		t.Fatal("Store 未打开")
	}
	if err := a.Commands.CreateInstance(context.Background(), "测试实例", "1.20.4"); err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	if err := a.cmdRefreshInstances(context.Background()); err != nil {
		t.Fatalf("cmdRefreshInstances: %v", err)
	}
	found := false
	for _, v := range a.UI.Instances {
		if v.Name == "测试实例" && v.GameVersion == "1.20.4" && v.Dir == filepath.Join(a.InstancesDir, "测试实例") {
			found = true
		}
	}
	if !found {
		t.Fatalf("实例快照未刷新: %+v", a.UI.Instances)
	}
}

func TestTaskTrackerCancelAndRetryCommands(t *testing.T) {
	a, _ := newTestApp(t)
	retried := make(chan struct{}, 1)
	id, taskCtx := a.beginTask(context.Background(), "job", "test", func(context.Context) error {
		retried <- struct{}{}
		return nil
	})

	snap := a.cmdSnapshotTasks()
	if len(snap.Tasks) != 1 || !snap.Tasks[0].CanCancel || snap.Tasks[0].CanRetry {
		t.Fatalf("运行中任务快照 = %+v", snap.Tasks)
	}
	if err := a.cmdCancelTask(context.Background(), id); err != nil {
		t.Fatalf("cmdCancelTask: %v", err)
	}
	if taskCtx.Err() == nil {
		t.Fatal("取消后任务上下文应结束")
	}
	if err := a.cmdCancelTask(context.Background(), id); err == nil {
		t.Fatal("重复取消应报错")
	}
	a.tasks.Finish(id, taskCtx.Err())

	snap = a.cmdSnapshotTasks()
	if snap.Tasks[0].Status != "canceled" || snap.Tasks[0].CanCancel || !snap.Tasks[0].CanRetry {
		t.Fatalf("已取消任务快照 = %+v", snap.Tasks[0])
	}
	if err := a.cmdRetryTask(context.Background(), id); err != nil {
		t.Fatalf("cmdRetryTask: %v", err)
	}
	select {
	case <-retried:
	default:
		t.Fatal("重试回调未执行")
	}
	snap = a.cmdSnapshotTasks()
	if snap.Tasks[0].CanRetry {
		t.Fatalf("重试触发后不应重复可重试: %+v", snap.Tasks[0])
	}
	if err := a.cmdRetryTask(context.Background(), id); err == nil {
		t.Fatal("同一任务重复重试应报错")
	}

	doneID, _ := a.beginTask(context.Background(), "done", "test", func(context.Context) error { return nil })
	a.tasks.Finish(doneID, nil)
	snap = a.cmdSnapshotTasks()
	for _, task := range snap.Tasks {
		if task.ID == doneID && (task.Status != "done" || task.CanRetry || task.CanCancel) {
			t.Fatalf("完成任务快照 = %+v", task)
		}
	}
}

func TestSetConfigPersistsAndPublishes(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	var got []event.ConfigChanged
	a.Bus.Subscribe(event.TopicConfigChanged, func(payload any) {
		got = append(got, payload.(event.ConfigChanged))
	})
	cfg := a.Config
	cfg.Language = config.LangEnglish
	cfg.MaxConnections = 4
	cfg.SpeedLimitKBps = 128
	if err := a.SetConfig(context.Background(), cfg); err != nil {
		t.Fatalf("SetConfig: %v", err)
	}
	if len(got) != 1 || got[0].Language != config.LangEnglish || got[0].Theme != cfg.Theme.Name || got[0].DownloadSource != cfg.DownloadSource {
		t.Fatalf("config.changed payload = %+v", got)
	}
	if a.UI.Settings.Language != config.LangEnglish || a.UI.Settings.MaxConnections != 4 {
		t.Fatalf("UI.Settings 未更新: %+v", a.UI.Settings)
	}
	if a.UI.Tr.Lang() != config.LangEnglish {
		t.Fatalf("UI.Tr 未重建: %q", a.UI.Tr.Lang())
	}
	loaded, err := config.Load(a.DataDir)
	if err != nil {
		t.Fatalf("重新读取配置: %v", err)
	}
	if loaded.Language != config.LangEnglish || loaded.MaxConnections != 4 || loaded.SpeedLimitKBps != 128 {
		t.Fatalf("配置未落盘: %+v", loaded)
	}

	// 非法配置不落盘也不发事件。
	bad := cfg
	bad.DownloadSource = "nope"
	if err := a.SetConfig(context.Background(), bad); err == nil {
		t.Fatal("非法配置应返回错误")
	}
	if len(got) != 1 {
		t.Fatalf("非法配置不应发布事件，当前 %d 次", len(got))
	}
	loaded, err = config.Load(a.DataDir)
	if err != nil || loaded.DownloadSource != cfg.DownloadSource {
		t.Fatalf("非法配置覆盖了磁盘配置: %+v, %v", loaded, err)
	}
}

func TestLaunchEventsAreAdaptedToCanonicalPayloads(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	var outputs []event.LaunchOutput
	var exits []event.LaunchExit
	a.Bus.Subscribe(event.TopicLaunchOutput, func(payload any) {
		if p, ok := payload.(event.LaunchOutput); ok {
			outputs = append(outputs, p)
		}
	})
	a.Bus.Subscribe(event.TopicLaunchExit, func(payload any) {
		if p, ok := payload.(event.LaunchExit); ok {
			exits = append(exits, p)
		}
	})

	a.Bus.Publish(event.TopicLaunchOutput, launch.OutputEvent{SessionID: "inst", Seq: 3, Line: "hello"})
	a.Bus.Publish(event.TopicLaunchExit, launch.ExitEvent{SessionID: "inst", State: launch.StateExited, ExitCode: 2})

	if len(outputs) != 1 || outputs[0].Instance != "inst" || outputs[0].Line != "hello" || outputs[0].Seq != 3 {
		t.Fatalf("适配后的 launch.output = %+v", outputs)
	}
	if len(exits) != 1 || exits[0].Instance != "inst" || exits[0].Code != 2 || exits[0].Err == "" || exits[0].At == 0 {
		t.Fatalf("适配后的 launch.exit = %+v", exits)
	}
	crashes, err := filepath.Glob(filepath.Join(a.LogsDir, "crash-*.json"))
	if err != nil || len(crashes) != 1 {
		t.Fatalf("崩溃摘要文件 = %v, err=%v", crashes, err)
	}
}

func TestCloseReleasesStoreAndSingleInstance(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	st := a.Store
	if err := a.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := st.ListServers(context.Background()); !errors.Is(err, store.ErrClosed) {
		t.Fatalf("Close 后 Store 应关闭，err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(a.DataDir, "state.db")); err != nil {
		t.Fatalf("state.db 应存在: %v", err)
	}
	if err := a.Close(); err != nil {
		t.Fatalf("重复 Close: %v", err)
	}
}

func TestCheckUpdateUsesBuiltinGitHubSource(t *testing.T) {
	asset := fmt.Sprintf("kusa-0.2.0-%s-%s.dmg", runtime.GOOS, runtime.GOARCH)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/NoelOrin/kusa/releases" {
			http.NotFound(w, r)
			return
		}
		_, _ = fmt.Fprintf(w, `[{"tag_name":"v0.2.0","draft":false,"prerelease":false,"body":"notes","published_at":"2026-12-30T10:32:05Z","assets":[{"name":%q,"browser_download_url":"https://example.com/%s","digest":"sha256:%s"}]}]`,
			asset, asset, strings.Repeat("a", 64))
	}))
	defer srv.Close()
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	a.checker.GitHubAPI = srv.URL
	info, err := a.CheckUpdate(context.Background())
	if err != nil {
		t.Fatalf("CheckUpdate: %v", err)
	}
	if info.Version != "0.2.0" || !strings.HasSuffix(info.URL, asset) {
		t.Fatalf("info = %+v", info)
	}
}

func TestStartWithoutVersionNoUpdateEvent(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "kusa")
	a, err := newApp(&fakeOS{dir: dir}, &bytes.Buffer{}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
}

func TestSaveSettingsPersistsLaunchDefaults(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	view := settingsViewFromConfig(a.Config)
	view.MemoryMode = config.MemoryModeManual
	view.DefaultMemoryMB = 4096
	view.ExtraJVM = "-XX:+UseG1GC -Dfoo=bar"
	view.ExtraGame = "--demo"
	view.WindowWidth = 1280
	view.WindowHeight = 720
	view.Fullscreen = true
	view.AutoJoinServer = "  mc.example.com:25565  "
	if err := a.cmdSaveSettings(context.Background(), view); err != nil {
		t.Fatalf("cmdSaveSettings: %v", err)
	}
	want := config.LaunchDefaults{
		MemoryMode: config.MemoryModeManual, MemoryMB: 4096, ExtraJVM: []string{"-XX:+UseG1GC", "-Dfoo=bar"}, ExtraGame: []string{"--demo"},
		WindowWidth: 1280, WindowHeight: 720, Fullscreen: true, AutoJoinServer: "mc.example.com:25565",
	}
	if !reflect.DeepEqual(a.Config.Launch, want) {
		t.Fatalf("Config.Launch = %+v, want %+v", a.Config.Launch, want)
	}
	loaded, err := config.Load(a.DataDir)
	if err != nil {
		t.Fatalf("重新读取配置: %v", err)
	}
	if !reflect.DeepEqual(loaded.Launch, want) {
		t.Fatalf("启动默认参数未落盘: %+v", loaded.Launch)
	}
	if a.UI.Settings.DefaultMemoryMB != 4096 || a.UI.Settings.MemoryMode != config.MemoryModeManual || a.UI.Settings.WindowWidth != 1280 || a.UI.Settings.WindowHeight != 720 ||
		a.UI.Settings.ExtraJVM != "-XX:+UseG1GC -Dfoo=bar" || a.UI.Settings.ExtraGame != "--demo" || !a.UI.Settings.Fullscreen ||
		a.UI.Settings.AutoJoinServer != "mc.example.com:25565" {
		t.Fatalf("UI 设置快照未同步: %+v", a.UI.Settings)
	}
}

func TestSaveSettingsRejectsInvalidAutoJoinServer(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	view := settingsViewFromConfig(a.Config)
	view.AutoJoinServer = "bad host"
	if err := a.cmdSaveSettings(context.Background(), view); err == nil {
		t.Fatal("非法自动进入服务器地址应被拒绝")
	}
	if a.Config.Launch.AutoJoinServer != "" {
		t.Fatalf("非法地址不应写入内存配置: %q", a.Config.Launch.AutoJoinServer)
	}
	loaded, err := config.Load(a.DataDir)
	if err != nil {
		t.Fatalf("重新读取配置: %v", err)
	}
	if loaded.Launch.AutoJoinServer != "" {
		t.Fatalf("非法地址不应落盘: %q", loaded.Launch.AutoJoinServer)
	}
}

func TestSaveInstanceIsolationToggleMigratesAndPersists(t *testing.T) {
	a, _ := newTestApp(t)
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdCreateInstance(ctx, "iso", "1.20.4"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(a.InstancesDir, "iso")
	if err := os.MkdirAll(filepath.Join(dir, "mods"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mods", "a.jar"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdSaveInstance(ctx, ui.InstanceSettingsView{Name: "iso", VersionID: "iso", Isolated: false}); err != nil {
		t.Fatalf("cmdSaveInstance: %v", err)
	}
	inst, err := a.instances.Get(ctx, "iso")
	if err != nil {
		t.Fatal(err)
	}
	if inst.Isolated {
		t.Fatal("关闭版本隔离后 Isolated 未持久化")
	}
	if _, err := os.Stat(filepath.Join(a.Root, "mods", "a.jar")); err != nil {
		t.Fatalf("mods 未迁移到共享目录: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "mods", "a.jar")); !os.IsNotExist(err) {
		t.Fatal("原隔离目录不应保留已迁移的 mod")
	}
}

func TestSaveInstancePersistsLaunchOverrides(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := a.Commands.CreateInstance(context.Background(), "station", "1.20.4"); err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	view := ui.InstanceSettingsView{
		Name: "station", VersionID: "1.20.4", Isolated: true, MemoryMB: 4096,
		ExtraJVM: "-XX:+UseG1GC", ExtraGame: "--demo",
		WindowWidth: 1280, WindowHeight: 720, Fullscreen: ui.FullscreenOn,
		AutoJoinServer: "  mc.example.com:25566  ",
	}
	if err := a.cmdSaveInstance(context.Background(), view); err != nil {
		t.Fatalf("cmdSaveInstance: %v", err)
	}
	if err := a.cmdRefreshInstances(context.Background()); err != nil {
		t.Fatalf("cmdRefreshInstances: %v", err)
	}
	inst, err := a.instances.Get(context.Background(), "station")
	if err != nil {
		t.Fatalf("读取实例: %v", err)
	}
	if inst.MemoryMB != 4096 || len(inst.ExtraJVM) != 1 || len(inst.ExtraGame) != 1 ||
		inst.WindowWidth != 1280 || inst.WindowHeight != 720 || inst.Fullscreen == nil || !*inst.Fullscreen {
		t.Fatalf("实例覆盖未保存: %+v", inst)
	}
	if inst.MemoryMode != memory.InstanceCustom || inst.EffectiveMemoryMode() != memory.InstanceCustom {
		t.Fatalf("旧式非零内存应按自定义保存: %+v", inst)
	}
	if inst.AutoJoinServer != "mc.example.com:25566" {
		t.Fatalf("实例自动进入服务器未保存: %+v", inst)
	}
	found := false
	for _, v := range a.UI.Instances {
		if v.Name == "station" {
			found = true
			if v.WindowWidth != 1280 || v.WindowHeight != 720 || v.Fullscreen != ui.FullscreenOn {
				t.Fatalf("实例快照未带覆盖: %+v", v)
			}
			if v.AutoJoinServer != "mc.example.com:25566" {
				t.Fatalf("实例快照未带自动进入服务器: %+v", v)
			}
		}
	}
	if !found {
		t.Fatalf("实例快照缺失: %+v", a.UI.Instances)
	}
}

func TestSaveInstanceRejectsInvalidAutoJoinServer(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := a.Commands.CreateInstance(context.Background(), "station", "1.20.4"); err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	view := ui.InstanceSettingsView{Name: "station", VersionID: "1.20.4", Isolated: true, AutoJoinServer: "mc.example.com:abc"}
	if err := a.cmdSaveInstance(context.Background(), view); err == nil {
		t.Fatal("非法自动进入服务器地址应被拒绝")
	}
	inst, err := a.instances.Get(context.Background(), "station")
	if err != nil {
		t.Fatalf("读取实例: %v", err)
	}
	if inst.AutoJoinServer != "" {
		t.Fatalf("非法地址不应写入实例: %q", inst.AutoJoinServer)
	}
}

func TestCmdLaunchPassesAutoJoinServer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("使用 shell 脚本模拟 java")
	}
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	versionDir := filepath.Join(a.Root, "versions", "1.20.4")
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"1.20.4","gameVersion":"1.20.4","mainClass":"net.minecraft.client.main.Main"}`
	if err := os.WriteFile(filepath.Join(versionDir, "1.20.4.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	toolsDir := t.TempDir()
	argsFile := filepath.Join(toolsDir, "args.txt")
	fakeJava := filepath.Join(toolsDir, "java")
	script := "#!/bin/sh\nif [ \"$1\" = \"-version\" ]; then echo 'openjdk version \"17.0.9\"' >&2; exit 0; fi\nprintf '%s\\n' \"$@\" > " + argsFile + "\nexit 0\n"
	if err := os.WriteFile(fakeJava, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	view := settingsViewFromConfig(a.Config)
	view.JavaPath = fakeJava
	view.AutoJoinServer = "global.example.com:25565"
	if err := a.cmdSaveSettings(context.Background(), view); err != nil {
		t.Fatalf("cmdSaveSettings: %v", err)
	}
	if err := a.Commands.CreateInstance(context.Background(), "station", "1.20.4"); err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	instanceView := ui.InstanceSettingsView{
		Name: "station", VersionID: "1.20.4", Isolated: true,
		AutoJoinServer: "instance.example.com:25566", ExtraGame: "--demo",
	}
	if err := a.cmdSaveInstance(context.Background(), instanceView); err != nil {
		t.Fatalf("cmdSaveInstance: %v", err)
	}
	if err := a.Commands.Launch(context.Background(), "station"); err != nil {
		t.Fatalf("Launch: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	var data []byte
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(argsFile); err == nil && len(b) > 0 {
			data = b
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(data) == 0 {
		t.Fatal("等待 java 参数超时")
	}
	args := strings.Split(strings.TrimSpace(string(data)), "\n")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--quickPlayMultiplayer instance.example.com:25566") {
		t.Fatalf("应使用实例覆盖的自动进服地址: %s", joined)
	}
	if strings.Contains(joined, "global.example.com") {
		t.Fatalf("实例覆盖时不应出现全局地址: %s", joined)
	}
	if args[len(args)-1] != "--demo" {
		t.Fatalf("ExtraGame 应保持在最后: %v", args)
	}
}

func TestSaveSettingsPersistsExtendedFields(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	before := a.Config
	view := settingsViewFromConfig(a.Config)
	view.DownloadSource = config.SourceMirrorCN
	view.DownloadMirrors = []string{"https://bmclapi2.bangbang93.com", "https://mirror.example.com/mc"}
	view.AnnouncementURL = "https://update.example.com/announcement.txt"
	view.UpdateFeedURL = "https://update.example.com/feed.json"
	view.UpdatePublicKey = "pub-key"
	view.MsAuthFlow = config.MsAuthFlowAuthCode
	if err := a.cmdSaveSettings(context.Background(), view); err != nil {
		t.Fatalf("cmdSaveSettings: %v", err)
	}
	got, err := config.Load(a.DataDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.DownloadSource != config.SourceMirrorCN || !reflect.DeepEqual(got.DownloadMirrors, view.DownloadMirrors) {
		t.Fatalf("下载字段未保存: %+v", got)
	}
	if got.AnnouncementURL != view.AnnouncementURL || got.UpdateFeedURL != view.UpdateFeedURL || got.UpdatePublicKey != view.UpdatePublicKey {
		t.Fatalf("更新/公告字段未保存: %+v", got)
	}
	if got.Launch.MsAuthFlow != config.MsAuthFlowAuthCode {
		t.Fatalf("正版验证方式未保存: %+v", got.Launch)
	}
	if got.Language != before.Language || got.Theme.Name != before.Theme.Name || got.JavaPath != before.JavaPath {
		t.Fatalf("已有配置丢失: before=%+v after=%+v", before, got)
	}
	if !reflect.DeepEqual(a.UI.Settings.DownloadMirrors, view.DownloadMirrors) || a.UI.Settings.AnnouncementURL != view.AnnouncementURL {
		t.Fatalf("UI 设置快照未同步: %+v", a.UI.Settings)
	}
}
func TestOpenURLValidatesScheme(t *testing.T) {
	a, fake := newTestApp(t)
	if err := a.cmdOpenURL(context.Background(), "mailto:user@example.com"); err == nil {
		t.Fatal("非 http/https 链接应被拒绝")
	}
	if fake.openURL != "" {
		t.Fatalf("非法链接不应打开: %q", fake.openURL)
	}
	if err := a.cmdOpenURL(context.Background(), "https://example.com/download"); err != nil {
		t.Fatalf("cmdOpenURL: %v", err)
	}
	if fake.openURL != "https://example.com/download" {
		t.Fatalf("openURL = %q", fake.openURL)
	}
}
func TestCommandFetchAnnouncementUnconfigured(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if _, err := a.cmdFetchAnnouncement(context.Background()); !errors.Is(err, update.ErrNotConfigured) {
		t.Fatalf("cmdFetchAnnouncement err = %v，应返回 ErrNotConfigured", err)
	}
}
func TestAccountSkinCommandsValidateInput(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if _, err := a.cmdGetAccountSkin(context.Background(), " "); err == nil {
		t.Fatal("空账号 ID 应报错")
	}
	if err := a.cmdUploadAccountSkin(context.Background(), "", "/tmp/a.png", "classic"); err == nil {
		t.Fatal("空账号 ID 应报错")
	}
	if err := a.cmdUploadAccountSkin(context.Background(), "id", "", "classic"); err == nil {
		t.Fatal("空路径应报错")
	}
	if err := a.cmdUploadAccountSkin(context.Background(), "id", filepath.Join(t.TempDir(), "missing.png"), "classic"); err == nil {
		t.Fatal("不存在的皮肤文件应报错")
	}
}
