package ui

import (
	"testing"
)

func TestLogRingKeepsCapacityAndDropsOldest(t *testing.T) {
	r := NewLogRing(3)
	if r.Len() != 0 {
		t.Fatalf("初始长度 = %d", r.Len())
	}
	for i := 1; i <= 5; i++ {
		r.Push(LogLine{Seq: uint64(i), Instance: "a", Line: "line"})
	}
	lines := r.Lines()
	if len(lines) != 3 {
		t.Fatalf("Lines() 长度 = %d, want 3", len(lines))
	}
	for i, want := range []uint64{3, 4, 5} {
		if lines[i].Seq != want {
			t.Fatalf("Lines()[%d].Seq = %d, want %d", i, lines[i].Seq, want)
		}
	}
}

func TestLogRingLinesReturnsCopy(t *testing.T) {
	r := NewLogRing(2)
	r.Push(LogLine{Seq: 1, Line: "a"})
	got := r.Lines()
	got[0].Line = "mutated"
	if again := r.Lines(); again[0].Line != "a" {
		t.Fatalf("修改 Lines() 结果不应影响内部缓冲，得到 %q", again[0].Line)
	}
}

func TestLogRingNormalizesInvalidCapacity(t *testing.T) {
	r := NewLogRing(0)
	r.Push(LogLine{Seq: 1})
	r.Push(LogLine{Seq: 2})
	lines := r.Lines()
	if len(lines) != 1 || lines[0].Seq != 2 {
		t.Fatalf("容量为 0 时应退化为 1，得到 %+v", lines)
	}
}

func TestProgressViewMergeAndPercent(t *testing.T) {
	p := ProgressView{}
	p.Merge(ProgressView{Name: "client.jar", Step: "official", Done: 10, Total: 40, SpeedBPS: 100})
	if p.Percent() != 0.25 {
		t.Fatalf("Percent() = %v, want 0.25", p.Percent())
	}
	p.Merge(ProgressView{Done: 50, Total: 40, SpeedBPS: 200})
	if p.Name != "client.jar" || p.Step != "official" {
		t.Fatalf("合并不应清空已有名称/步骤: %+v", p)
	}
	if p.Percent() != 1 {
		t.Fatalf("Percent() 应夹到 1，得到 %v", p.Percent())
	}
	if (ProgressView{}).Percent() != 0 {
		t.Fatal("Total 为 0 时 Percent 应为 0")
	}
}

func TestSettingsDraftRoundTrip(t *testing.T) {
	v := SettingsView{
		Language:               "zh-CN",
		ThemeName:              "warm",
		DownloadSource:         "official",
		DownloadMirrors:        []string{"https://bmclapi2.bangbang93.com", "https://mirror.example.com"},
		AnnouncementURL:        "https://example.com/announcement.txt",
		UpdateFeedURL:          "https://example.com/feed.json",
		UpdatePublicKey:        "pub-key",
		MicrosoftClientID:      "client-id",
		MicrosoftRedirectURI:   "http://127.0.0.1:8765/callback",
		JavaPath:               "/tmp/java",
		PreferMojang:           true,
		MaxConcurrentDownloads: 4,
		MaxConnections:         16,
		SpeedLimitKBps:         2048,
		DefaultMemoryMB:        3072,
		MemoryMode:             "auto",
		ExtraJVM:               "-XX:+UseG1GC -Dfoo=bar",
		ExtraGame:              "--demo",
		WindowWidth:            1280,
		WindowHeight:           720,
		Fullscreen:             true,
		AutoJoinServer:         "mc.example.com:25565",
	}
	got := draftFromSettings(v).View()
	if !settingsEqual(got, v) {
		t.Fatalf("往返后 = %+v, want %+v", got, v)
	}
}

func TestSettingsDraftParsesMirrorList(t *testing.T) {
	s := SettingsDraft{DownloadMirrors: " https://a.example , https://b.example\n\nhttps://c.example "}
	got := s.View().DownloadMirrors
	want := []string{"https://a.example", "https://b.example", "https://c.example"}
	if !settingsEqual(SettingsView{DownloadMirrors: got}, SettingsView{DownloadMirrors: want}) {
		t.Fatalf("镜像列表 = %v, want %v", got, want)
	}
}
