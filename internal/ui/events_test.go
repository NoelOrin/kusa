package ui

import (
	"sync"
	"testing"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/theme"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func TestDrainEventsUpdatesSnapshots(t *testing.T) {
	s := NewState(i18n.LangChinese)
	s.Instances = []InstanceView{{Name: "survival", VersionID: "1.20.4"}}
	s.Settings = SettingsView{Language: i18n.LangChinese, ThemeName: "default"}

	mgr, err := theme.NewManager(theme.Default(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.Theme = mgr
	s.Themes = map[string]theme.Theme{
		"warm": {Name: "warm", Mode: theme.ModeDark},
	}

	bus := event.NewBus()
	unsub := s.Subscribe(bus)
	defer unsub()

	bus.Publish(event.TopicDownloadProgress, event.DownloadProgress{
		Name: "client.jar", Source: "official", Done: 10, Total: 100, SpeedBPS: 12.5,
	})
	bus.Publish(event.TopicInstallProgress, event.InstallProgress{
		VersionID: "1.20.4", Step: "library", Done: 2, Total: 5,
	})
	bus.Publish(event.TopicLaunchOutput, event.LaunchOutput{Instance: "survival", Seq: 1, Line: "hello"})
	bus.Publish(event.TopicLaunchExit, event.LaunchExit{Instance: "survival", Code: 1, Err: "boom", At: 1700000000})
	bus.Publish(event.TopicConfigChanged, event.ConfigChanged{
		Language: i18n.LangEnglish, Theme: "warm", DownloadSource: "bmclapi",
	})
	bus.Publish(event.TopicUpdateAvailable, event.UpdateAvailable{
		Version: "0.2.0", URL: "https://example.com", Notes: "notes", PublishedAt: 1700000000,
	})

	s.drainEvents()

	if s.Downloads.Name != "client.jar" || s.Downloads.Step != "official" ||
		s.Downloads.Done != 10 || s.Downloads.Total != 100 || s.Downloads.SpeedBPS != 12.5 {
		t.Fatalf("Downloads = %+v", s.Downloads)
	}
	if s.Installs.Name != "1.20.4" || s.Installs.Step != "library" ||
		s.Installs.Done != 2 || s.Installs.Total != 5 {
		t.Fatalf("Installs = %+v", s.Installs)
	}
	if len(s.RecentLog) != 1 || s.RecentLog[0].Line != "hello" || s.RecentLog[0].Seq != 1 {
		t.Fatalf("RecentLog = %+v", s.RecentLog)
	}
	if s.Instances[0].Running {
		t.Fatal("退出后实例不应仍为运行中")
	}
	if len(s.Crashes) != 1 || s.Crashes[0].Reason != "boom" || s.Crashes[0].At != 1700000000 {
		t.Fatalf("Crashes = %+v", s.Crashes)
	}
	if s.Settings.Language != i18n.LangEnglish || s.Settings.ThemeName != "warm" ||
		s.Settings.DownloadSource != "bmclapi" {
		t.Fatalf("Settings = %+v", s.Settings)
	}
	if s.Tr.Lang() != i18n.LangEnglish {
		t.Fatalf("Tr.Lang() = %q, want en-US", s.Tr.Lang())
	}
	if got := s.Theme.Current(); got == nil || got.Theme.Name != "warm" {
		t.Fatalf("主题未切换到 warm: %+v", got)
	}
	if !s.Update.Available || s.Update.Version != "0.2.0" {
		t.Fatalf("Update = %+v", s.Update)
	}
}

func TestDrainEventsKeepsProgressLatest(t *testing.T) {
	s := NewState(i18n.LangChinese)
	bus := event.NewBus()
	defer s.Subscribe(bus)()

	bus.Publish(event.TopicDownloadProgress, event.DownloadProgress{Name: "a", Done: 1, Total: 10})
	bus.Publish(event.TopicDownloadProgress, event.DownloadProgress{Name: "b", Done: 9, Total: 10})
	s.drainEvents()

	if s.Downloads.Name != "b" || s.Downloads.Done != 9 {
		t.Fatalf("应合并为最新快照，得到 %+v", s.Downloads)
	}
}

func TestUpdateProgressEventUpdatesApplySnapshot(t *testing.T) {
	s := NewState(i18n.LangChinese)
	s.Update = UpdateView{Available: true, Version: "0.2.0"}
	s.UpdateApply = UpdateApplyView{Active: true, Stage: event.UpdateStageDownloading}
	bus := event.NewBus()
	defer s.Subscribe(bus)()

	bus.Publish(event.TopicUpdateProgress, event.UpdateProgress{
		Version: "0.2.0", Stage: event.UpdateStageInstalling, Done: 5, Total: 10, SpeedBPS: 256,
	})
	s.drainEvents()
	if s.UpdateApply.Stage != event.UpdateStageInstalling || s.UpdateApply.Done != 5 ||
		s.UpdateApply.Total != 10 || s.UpdateApply.SpeedBPS != 256 || !s.UpdateApply.Active {
		t.Fatalf("UpdateApply = %+v", s.UpdateApply)
	}

	// 非本版本或未在应用时忽略进度事件。
	bus.Publish(event.TopicUpdateProgress, event.UpdateProgress{Version: "9.9.9", Stage: event.UpdateStageVerifying})
	s.drainEvents()
	if s.UpdateApply.Stage != event.UpdateStageInstalling {
		t.Fatalf("其他版本进度不应覆盖当前状态: %+v", s.UpdateApply)
	}
	s.UpdateApply.Active = false
	bus.Publish(event.TopicUpdateProgress, event.UpdateProgress{Version: "0.2.0", Stage: event.UpdateStageVerifying})
	s.drainEvents()
	if s.UpdateApply.Stage != event.UpdateStageInstalling {
		t.Fatalf("完成后不应再接受进度: %+v", s.UpdateApply)
	}
}

func TestLaunchOutputMarksInstanceRunning(t *testing.T) {
	s := NewState(i18n.LangChinese)
	s.Instances = []InstanceView{{Name: "survival", VersionID: "1.20.4"}}
	bus := event.NewBus()
	defer s.Subscribe(bus)()

	bus.Publish(event.TopicLaunchOutput, event.LaunchOutput{Instance: "survival", Seq: 1, Line: "started"})
	s.drainEvents()

	if !s.Instances[0].Running {
		t.Fatal("收到输出后实例应标记为运行中")
	}
	if len(s.RecentLog) != 1 || s.RecentLog[0].Instance != "survival" {
		t.Fatalf("RecentLog = %+v", s.RecentLog)
	}
}

func TestUnsubscribeStopsDelivery(t *testing.T) {
	s := NewState(i18n.LangChinese)
	bus := event.NewBus()
	unsub := s.Subscribe(bus)
	unsub()
	bus.Publish(event.TopicUpdateAvailable, event.UpdateAvailable{Version: "1.0.0"})
	s.drainEvents()
	if s.Update.Available {
		t.Fatal("退订后不应再收到事件")
	}
}

func TestThemeApplyFailureKeepsOldThemeAndRecordsError(t *testing.T) {
	s := NewState(i18n.LangChinese)
	mgr, err := theme.NewManager(theme.Default(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.Theme = mgr
	s.Themes = map[string]theme.Theme{
		"broken": {Name: "broken", Mode: "bogus"},
	}
	bus := event.NewBus()
	defer s.Subscribe(bus)()

	bus.Publish(event.TopicConfigChanged, event.ConfigChanged{Theme: "broken"})
	s.drainEvents()

	if s.LastError == "" {
		t.Fatal("主题失败应记录 LastError")
	}
	if got := s.Theme.Current(); got == nil || got.Theme.Name != "default" {
		t.Fatalf("主题失败后应保留旧主题，得到 %+v", got)
	}
}

func TestPublisherIsNotBlockedWithoutDrain(t *testing.T) {
	s := NewState(i18n.LangChinese)
	bus := event.NewBus()
	defer s.Subscribe(bus)()

	for i := 0; i < 1000; i++ {
		bus.Publish(event.TopicDownloadProgress, event.DownloadProgress{Name: "a", Done: int64(i), Total: 1000})
	}
	// 只要能走到这里，说明发布方没有因通道写满而阻塞。
}

func TestConcurrentPublishAndDrain(t *testing.T) {
	s := NewState(i18n.LangChinese)
	bus := event.NewBus()
	defer s.Subscribe(bus)()

	const publishers = 8
	const perPublisher = 100
	var wg sync.WaitGroup
	for p := 0; p < publishers; p++ {
		wg.Add(1)
		go func(p int) {
			defer wg.Done()
			for i := 0; i < perPublisher; i++ {
				bus.Publish(event.TopicLaunchOutput, event.LaunchOutput{
					Instance: "survival", Seq: uint64(p*perPublisher + i + 1), Line: "line",
				})
				bus.Publish(event.TopicDownloadProgress, event.DownloadProgress{Done: int64(i), Total: perPublisher})
			}
		}(p)
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	for {
		select {
		case <-done:
			s.drainEvents()
			if len(s.logs.Lines()) == 0 {
				t.Fatal("并发发布后应至少保留一些日志行")
			}
			return
		default:
			s.drainEvents()
		}
	}
}
