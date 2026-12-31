package ui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func TestLaunchAccountCardShowsStagesAndCancels(t *testing.T) {
	s := testState(PageLaunch)
	s.Accounts = []AccountView{{ID: "acc1", Method: "microsoft", Username: "Steve", UUID: "uuid-1"}}
	s.ActiveAccountID = "acc1"
	s.Sessions = []SessionView{{Instance: "survival", PID: 4242, State: "starting"}}
	s.LaunchStages = map[string]string{"survival": "lwjgl"}
	var canceled string
	s.Commands.CancelLaunch = func(ctx context.Context, instance string) error {
		canceled = instance
		return nil
	}
	tt := ui.NewTester(s.View, 1000, 900)
	if !tt.HasText(s.tr(i18n.HomeAccountTitle)) || !tt.HasText("Steve") || !tt.HasText(s.tr(i18n.HomeStageLwjgl)) {
		t.Fatalf("账号卡未渲染: %v", tt.Texts())
	}
	if err := tt.Click(s.tr(i18n.HomeCancelLaunch)); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	waitUI(t, s, func() bool { return canceled == "survival" })
}

func TestLaunchStageEventUpdatesState(t *testing.T) {
	s := testState(PageLaunch)
	s.applyEvent(event.Envelope{Topic: event.TopicLaunchStage, Payload: event.LaunchStage{Instance: "survival", Stage: "textures"}})
	if s.LaunchStages["survival"] != "textures" {
		t.Fatalf("stage = %q", s.LaunchStages["survival"])
	}
}

// 启动准备阶段的四个阶段都要映射到独立文案，而不是统一落到「正在启动…」。
func TestLaunchStageLabelsCoverPreparationStages(t *testing.T) {
	s := testState(PageLaunch)
	for _, tc := range []struct {
		stage string
		key   i18n.Key
	}{
		{"resolve", i18n.HomeStageResolve},
		{"preflight", i18n.HomeStagePreflight},
		{"java", i18n.HomeStageJava},
		{"prelaunch", i18n.HomeStagePrelaunch},
	} {
		if got, want := s.launchStageLabel(tc.stage), s.tr(tc.key); got != want {
			t.Fatalf("stage %q = %q, want %q", tc.stage, got, want)
		}
	}
}

// 启动准备结束（含取消）后清掉准备阶段，避免下次启动显示上次残留的阶段。
func TestLaunchStageClearedAfterLaunchReturns(t *testing.T) {
	s := testState(PageLaunch)
	s.LaunchStages["survival"] = "preflight"
	done := make(chan struct{})
	s.Commands.Launch = func(ctx context.Context, name string) error {
		close(done)
		return nil
	}
	s.launchSelected()
	<-done
	waitUI(t, s, func() bool {
		_, ok := s.LaunchStages["survival"]
		return !ok
	})
}

func TestLaunchSkinImageDecodes(t *testing.T) {
	s := testState(PageLaunch)
	s.Accounts = []AccountView{{ID: "acc1", Username: "Steve", Method: "offline"}}
	s.ActiveAccountID = "acc1"
	var pngBuf bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	img.SetNRGBA(8, 8, color.NRGBA{R: 255, A: 255})
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	s.Commands.GetAccountSkinImage = func(ctx context.Context, id string) ([]byte, error) {
		return pngBuf.Bytes(), nil
	}
	tt := ui.NewTester(s.View, 1000, 900)
	_ = tt
	waitUI(t, s, func() bool { return s.skinBitmap != nil })
}

func TestCustomHomepageLoadsAndHidesOtherCards(t *testing.T) {
	s := testState(PageLaunch)
	s.Settings.HomepagePreset = "custom"
	s.Settings.HomepageCustomPath = "/tmp/home.md"
	s.Commands.ReadTextFile = func(ctx context.Context, path string) (string, error) {
		return "# Hello\n- world", nil
	}
	tt := ui.NewTester(s.View, 1000, 900)
	waitUI(t, s, func() bool { return s.homepageCustom != "" })
	tt.Frame()
	if !tt.HasText("Hello") || !tt.HasText("world") {
		t.Fatalf("自定义主页未渲染: %v", tt.Texts())
	}
}

func TestHomepagePresetVisibility(t *testing.T) {
	s := testState(PageLaunch)
	s.Settings.HomepagePreset = "minimal"
	if !s.homepageCardVisible("continue") || !s.homepageCardVisible("recent") || s.homepageCardVisible("announcement") {
		t.Fatal("minimal 预设可见性错误")
	}
	s.Settings.HomepagePreset = "news"
	if s.homepageCardVisible("continue") || !s.homepageCardVisible("announcement") {
		t.Fatal("news 预设可见性错误")
	}
	s.Settings.HomepagePreset = "standard"
	s.Settings.HomepageShowRecent = false
	if s.homepageCardVisible("recent") {
		t.Fatal("standard 预设应遵循卡片开关")
	}
}

func TestDropModpackModJarAndUnsupported(t *testing.T) {
	s := testState(PageDownloadModpack)
	var imported string
	s.Commands.ImportModpack = func(ctx context.Context, path string) error {
		imported = path
		return nil
	}
	s.handleDroppedFiles([]string{"/tmp/pack.mrpack"})
	if s.confirm == nil {
		t.Fatal("拖入整合包应弹出确认")
	}
	s.confirmAccept()
	waitUI(t, s, func() bool { return imported == "/tmp/pack.mrpack" })

	s2 := testState(PageInstanceSettings)
	s2.InstanceSettingsDraft.Name = "survival"
	var modPath string
	s2.Commands.ImportMod = func(ctx context.Context, instance, path string) error {
		modPath = instance + ":" + path
		return nil
	}
	s2.handleDroppedFiles([]string{"/tmp/a.jar"})
	s2.confirmAccept()
	waitUI(t, s2, func() bool { return modPath == "survival:/tmp/a.jar" })

	s3 := testState(PageLaunch)
	s3.handleDroppedFiles([]string{"/tmp/a.exe"})
	if s3.LastError == "" {
		t.Fatal("不支持的文件应提示错误")
	}
}

func TestDropMarkdownSetsHomepage(t *testing.T) {
	s := testState(PageLaunch)
	var saved SettingsView
	s.Commands.SaveSettings = func(ctx context.Context, v SettingsView) error {
		saved = v
		return nil
	}
	s.handleDroppedFiles([]string{"/tmp/home.md"})
	waitUI(t, s, func() bool { return saved.HomepagePreset == "custom" && saved.HomepageCustomPath == "/tmp/home.md" })
}

func TestContextMenuOnInstanceRow(t *testing.T) {
	s := testState(PageInstances)
	tt := ui.NewTester(s.View, 1000, 900)
	if err := tt.RightClick("creative"); err != nil {
		t.Fatalf("right click: %v", err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click(s.tr(i18n.ActionSelect)); err != nil {
		t.Fatalf("click menu select: %v (%v)", err, tt.Texts())
	}
	tt.Advance(time.Second)
	if s.SelectedInstance != "creative" {
		t.Fatalf("右键选择实例后 SelectedInstance = %q", s.SelectedInstance)
	}
}

func TestWindowShortcutsSwitchTabsAndRevealHidden(t *testing.T) {
	s := testState(PageLaunch)
	tt := ui.NewTester(s.View, 1000, 900)
	tt.Key(ui.Cmd, ui.Key2)
	tt.Frame()
	if tab, ok := TabOfPage(s.Page); !ok || tab != TabDownload {
		t.Fatalf("Cmd+2 后页面 = %v", s.Page)
	}
	tt.Key(ui.Cmd, ui.Key4)
	tt.Frame()
	if tab, _ := TabOfPage(s.Page); tab != TabSetup {
		t.Fatalf("Cmd+4 后页面 = %v", s.Page)
	}
	tt.Key(0, ui.KeyF12)
	tt.Frame()
	if !s.revealHidden {
		t.Fatal("F12 应临时显示隐藏页面")
	}
}

func TestHiddenPagesVisibility(t *testing.T) {
	s := testState(PageDownloadMod)
	s.Settings.HiddenPages = []string{"download.mod"}
	if s.pageVisible(PageDownloadMod) {
		t.Fatal("隐藏页面不应显示")
	}
	if !s.pageVisible(PageDownloadInstall) {
		t.Fatal("未隐藏页面应显示")
	}
	s.revealHidden = true
	if !s.pageVisible(PageDownloadMod) {
		t.Fatal("F12 暂显时隐藏页面应显示")
	}
}

func TestInstanceAdvancedSettingsSave(t *testing.T) {
	s := testState(PageInstanceSettings)
	s.InstanceSettingsDraft = draftFromInstance(InstanceView{Name: "survival", VersionID: "1.20.4"})
	s.InstanceSettingsDraft.MemoryInitialMB = 768
	s.InstanceSettingsDraft.LockMemory = FullscreenOn
	s.InstanceSettingsDraft.CustomInfo = "我的生存"
	s.InstanceSettingsDraft.PreLaunchCommand = "echo hi"
	s.InstanceSettingsDraft.PreLaunchWait = FullscreenOn
	s.InstanceSettingsDraft.ProcessPriority = "high"
	s.InstanceSettingsDraft.IPStack = "ipv4"
	s.InstanceSettingsDraft.WindowTitle = "mine"
	s.InstanceSettingsDraft.DisableCrashAnalysis = FullscreenOff
	var got InstanceSettingsView
	s.Commands.SaveInstance = func(ctx context.Context, v InstanceSettingsView) error {
		got = v
		return nil
	}
	s.saveInstanceSettings()
	waitUI(t, s, func() bool { return got.MemoryInitialMB == 768 })
	if got.LockMemory != FullscreenOn || got.CustomInfo != "我的生存" || got.PreLaunchCommand != "echo hi" || got.PreLaunchWait != FullscreenOn || got.ProcessPriority != "high" || got.IPStack != "ipv4" || got.WindowTitle != "mine" || got.DisableCrashAnalysis != FullscreenOff {
		t.Fatalf("保存的实例高级设置 = %+v", got)
	}
}
