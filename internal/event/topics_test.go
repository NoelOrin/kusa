package event

import (
	"reflect"
	"testing"
)

func TestTopicConstants(t *testing.T) {
	want := map[string]string{
		"TopicDownloadProgress":  "download.progress",
		"TopicInstallProgress":   "install.progress",
		"TopicLaunchOutput":      "launch.output",
		"TopicLaunchExit":        "launch.exit",
		"TopicLaunchStage":       "launch.stage",
		"TopicConfigChanged":     "config.changed",
		"TopicUpdateAvailable":   "update.available",
		"TopicUpdateProgress":    "update.progress",
		"TopicAccountDeviceCode": "account.deviceCode",
	}
	got := map[string]string{
		"TopicDownloadProgress":  TopicDownloadProgress,
		"TopicInstallProgress":   TopicInstallProgress,
		"TopicLaunchOutput":      TopicLaunchOutput,
		"TopicLaunchExit":        TopicLaunchExit,
		"TopicLaunchStage":       TopicLaunchStage,
		"TopicConfigChanged":     TopicConfigChanged,
		"TopicUpdateAvailable":   TopicUpdateAvailable,
		"TopicUpdateProgress":    TopicUpdateProgress,
		"TopicAccountDeviceCode": TopicAccountDeviceCode,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("topics = %v, want %v", got, want)
	}
}

func TestPayloadSnapshots(t *testing.T) {
	_ = DownloadProgress{Name: "client.jar", Source: "official", Done: 10, Total: 100, SpeedBPS: 12.5}
	_ = InstallProgress{VersionID: "1.21", Step: "library", Done: 2, Total: 5}
	_ = LaunchOutput{Instance: "default", Line: "hello", Seq: 7}
	_ = LaunchExit{Instance: "default", Code: 0, Err: "", At: 1234567890}
	_ = ConfigChanged{Language: "zh-CN", Theme: "warm", DownloadSource: "official"}
	_ = UpdateAvailable{Version: "0.2.0", URL: "https://example.com", Notes: "notes", PublishedAt: 1234567890}
	_ = UpdateProgress{Version: "0.2.0", Stage: UpdateStageDownloading, Done: 10, Total: 100, SpeedBPS: 12.5}
	if UpdateStageDownloading != "downloading" || UpdateStageVerifying != "verifying" || UpdateStageInstalling != "installing" {
		t.Fatalf("更新阶段常量异常: %q/%q/%q", UpdateStageDownloading, UpdateStageVerifying, UpdateStageInstalling)
	}
	_ = Envelope{Topic: TopicConfigChanged, Payload: ConfigChanged{}}
}

func TestBusDeliversTypedEnvelope(t *testing.T) {
	bus := NewBus()
	var got Envelope
	unsub := bus.Subscribe(TopicUpdateAvailable, func(payload any) {
		got = Envelope{Topic: TopicUpdateAvailable, Payload: payload}
	})
	want := UpdateAvailable{Version: "0.2.0", URL: "https://example.com"}
	bus.Publish(TopicUpdateAvailable, want)
	if got.Topic != TopicUpdateAvailable || got.Payload != want {
		t.Fatalf("got %+v, want topic=%s payload=%+v", got, TopicUpdateAvailable, want)
	}
	unsub()
}
