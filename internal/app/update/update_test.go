package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/net"
)

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// feedServer 提供更新清单与更新包，清单中的 URL 指向自身。
func feedServer(t *testing.T, pkg []byte, sign func(feedDocument) feedDocument) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed.json":
			doc := feedDocument{
				Version:     "0.2.0",
				URL:         srv.URL + "/kusa-0.2.0.zip",
				SHA256:      sha256Hex(pkg),
				Notes:       "修复问题",
				PublishedAt: 1700000000,
			}
			if sign != nil {
				doc = sign(doc)
			}
			body, err := json.Marshal(doc)
			if err != nil {
				t.Errorf("marshal feed: %v", err)
			}
			_, _ = w.Write(body)
		case "/kusa-0.2.0.zip":
			_, _ = w.Write(pkg)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCheckUnconfiguredReturnsSentinel(t *testing.T) {
	c := NewChecker(event.NewBus(), net.New(1), t.TempDir(), "")
	c.CurrentVersion = "0.1.0"
	_, err := c.Check(context.Background())
	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v，应返回 ErrNotConfigured", err)
	}
}

func TestCheckPublishesNewerVersion(t *testing.T) {
	pkg := []byte("update package")
	srv := feedServer(t, pkg, nil)
	bus := event.NewBus()
	var got []event.UpdateAvailable
	bus.Subscribe(event.TopicUpdateAvailable, func(payload any) {
		got = append(got, payload.(event.UpdateAvailable))
	})
	c := NewChecker(bus, net.New(1), t.TempDir(), srv.URL+"/feed.json")
	c.CurrentVersion = "0.1.0"

	info, err := c.Check(context.Background())
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if info.Version != "0.2.0" || info.URL != srv.URL+"/kusa-0.2.0.zip" || info.SHA256 != sha256Hex(pkg) {
		t.Fatalf("info = %+v", info)
	}
	if len(got) != 1 {
		t.Fatalf("发布了 %d 次 update.available，want 1", len(got))
	}
	if got[0].Version != "0.2.0" || got[0].Notes != "修复问题" || got[0].PublishedAt != 1700000000 {
		t.Fatalf("payload = %+v", got[0])
	}
}

func TestCheckNoNewerVersionDoesNotPublish(t *testing.T) {
	pkg := []byte("pkg")
	srv := feedServer(t, pkg, func(d feedDocument) feedDocument {
		d.Version = "0.1.0"
		return d
	})
	bus := event.NewBus()
	count := 0
	bus.Subscribe(event.TopicUpdateAvailable, func(any) { count++ })
	c := NewChecker(bus, net.New(1), t.TempDir(), srv.URL+"/feed.json")
	c.CurrentVersion = "0.1.0"

	info, err := c.Check(context.Background())
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if count != 0 {
		t.Fatalf("无新版本时发布了 %d 次事件", count)
	}
	if info.Version != "" {
		t.Fatalf("无新版本时 info = %+v，应为空", info)
	}
}

func TestCheckVersionOrder(t *testing.T) {
	cases := []struct {
		cur, next string
		want      bool
	}{
		{"0.1.0", "0.2.0", true},
		{"0.9.0", "0.10.0", true},
		{"1.0.0", "0.9.9", false},
		{"0.1.0", "0.1.0", false},
		{"0.1.0", "0.1.1", true},
	}
	for _, tc := range cases {
		if got := isNewer(tc.next, tc.cur); got != tc.want {
			t.Errorf("isNewer(%q,%q) = %v, want %v", tc.next, tc.cur, got, tc.want)
		}
	}
}

func TestApplyVerifiesSHA256AndCleansUp(t *testing.T) {
	pkg := []byte("expected package")
	srv := feedServer(t, pkg, nil)
	launched := false
	c := NewChecker(event.NewBus(), net.New(1), t.TempDir(), srv.URL+"/feed.json")
	c.Launch = func(context.Context, string) error { launched = true; return nil }
	info := Info{Version: "0.2.0", URL: srv.URL + "/kusa-0.2.0.zip", SHA256: strings.Repeat("0", 64)}

	err := c.Apply(context.Background(), info)
	if !errors.Is(err, net.ErrChecksumMismatch) {
		t.Fatalf("err = %v，应返回 net.ErrChecksumMismatch", err)
	}
	if launched {
		t.Fatal("校验失败后不应启动安装器")
	}
	if _, statErr := os.Stat(filepath.Join(c.CacheDir, "update", "kusa-0.2.0.zip")); !os.IsNotExist(statErr) {
		t.Fatalf("校验失败后更新包仍存在: %v", statErr)
	}
	leftovers, _ := filepath.Glob(filepath.Join(c.CacheDir, "update", "*.part"))
	if len(leftovers) != 0 {
		t.Fatalf("残留 part 文件: %v", leftovers)
	}
}

func TestApplyDownloadsAndLaunches(t *testing.T) {
	pkg := []byte("new binary")
	srv := feedServer(t, pkg, nil)
	var launchedPath string
	c := NewChecker(event.NewBus(), net.New(1), t.TempDir(), srv.URL+"/feed.json")
	c.Launch = func(_ context.Context, path string) error { launchedPath = path; return nil }
	info := Info{Version: "0.2.0", URL: srv.URL + "/kusa-0.2.0.zip", SHA256: sha256Hex(pkg)}

	if err := c.Apply(context.Background(), info); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if launchedPath != filepath.Join(c.CacheDir, "update", "kusa-0.2.0.zip") {
		t.Fatalf("launchedPath = %q", launchedPath)
	}
	data, err := os.ReadFile(launchedPath)
	if err != nil || string(data) != string(pkg) {
		t.Fatalf("落盘内容错误: %q, %v", data, err)
	}
}

func TestApplyWithProgressReportsStagesAndEvents(t *testing.T) {
	pkg := []byte("new binary with progress")
	srv := feedServer(t, pkg, nil)
	bus := event.NewBus()
	var events []event.UpdateProgress
	bus.Subscribe(event.TopicUpdateProgress, func(payload any) {
		events = append(events, payload.(event.UpdateProgress))
	})
	var stages []string
	c := NewChecker(bus, net.New(1), t.TempDir(), srv.URL+"/feed.json")
	c.Launch = func(context.Context, string) error { return nil }
	info := Info{Version: "0.2.0", URL: srv.URL + "/kusa-0.2.0.zip", SHA256: sha256Hex(pkg)}

	if err := c.ApplyWithProgress(context.Background(), info, func(p ApplyProgress) {
		stages = append(stages, p.Stage)
	}); err != nil {
		t.Fatalf("ApplyWithProgress: %v", err)
	}
	if len(stages) == 0 || stages[0] != event.UpdateStageDownloading {
		t.Fatalf("进度阶段 = %v，应以下载开始", stages)
	}
	verifyAt, installAt := -1, -1
	for i, stage := range stages {
		if stage == event.UpdateStageVerifying && verifyAt < 0 {
			verifyAt = i
		}
		if stage == event.UpdateStageInstalling && installAt < 0 {
			installAt = i
		}
	}
	if verifyAt < 0 || installAt < 0 || installAt <= verifyAt || stages[len(stages)-1] != event.UpdateStageInstalling {
		t.Fatalf("阶段顺序异常: %v", stages)
	}
	if len(events) == 0 {
		t.Fatal("未发布 update.progress 事件")
	}
	for _, ev := range events {
		if ev.Version != "0.2.0" {
			t.Fatalf("事件版本 = %q", ev.Version)
		}
	}
	if events[len(events)-1].Stage != event.UpdateStageInstalling {
		t.Fatalf("末次事件 = %+v", events[len(events)-1])
	}
}

func TestApplyWithProgressStopsAtVerifyingOnChecksumFailure(t *testing.T) {
	pkg := []byte("tampered package")
	srv := feedServer(t, pkg, nil)
	launched := false
	c := NewChecker(event.NewBus(), net.New(1), t.TempDir(), srv.URL+"/feed.json")
	c.Launch = func(context.Context, string) error { launched = true; return nil }
	info := Info{Version: "0.2.0", URL: srv.URL + "/kusa-0.2.0.zip", SHA256: strings.Repeat("0", 64)}
	var stages []string

	err := c.ApplyWithProgress(context.Background(), info, func(p ApplyProgress) {
		stages = append(stages, p.Stage)
	})
	if !errors.Is(err, net.ErrChecksumMismatch) {
		t.Fatalf("err = %v，应返回 net.ErrChecksumMismatch", err)
	}
	if launched {
		t.Fatal("校验失败后不应启动安装器")
	}
	for _, stage := range stages {
		if stage == event.UpdateStageInstalling {
			t.Fatalf("校验失败不应进入安装阶段: %v", stages)
		}
	}
	if len(stages) == 0 || stages[len(stages)-1] != event.UpdateStageVerifying {
		t.Fatalf("校验失败阶段 = %v，应停在 verifying", stages)
	}
}

func TestCheckRejectsBadSignature(t *testing.T) {
	pkg := []byte("signed package")
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	srv := feedServer(t, pkg, func(d feedDocument) feedDocument {
		d.Signature = base64.StdEncoding.EncodeToString([]byte("forged"))
		return d
	})
	bus := event.NewBus()
	count := 0
	bus.Subscribe(event.TopicUpdateAvailable, func(any) { count++ })
	c := NewChecker(bus, net.New(1), t.TempDir(), srv.URL+"/feed.json")
	c.CurrentVersion = "0.1.0"
	c.PublicKey = base64.StdEncoding.EncodeToString(pub)
	if _, err := c.Check(context.Background()); !errors.Is(err, ErrSignature) {
		t.Fatalf("err = %v，应返回 ErrSignature", err)
	}
	if count != 0 {
		t.Fatal("验签失败不应发布事件")
	}
}

func TestCheckAcceptsSignedFeed(t *testing.T) {
	pkg := []byte("signed package")
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	srv := feedServer(t, pkg, func(d feedDocument) feedDocument {
		d.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(priv, signingPayload(d)))
		return d
	})
	c := NewChecker(event.NewBus(), net.New(1), t.TempDir(), srv.URL+"/feed.json")
	c.CurrentVersion = "0.1.0"
	c.PublicKey = base64.StdEncoding.EncodeToString(pub)
	info, err := c.Check(context.Background())
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if info.Version != "0.2.0" {
		t.Fatalf("info = %+v", info)
	}
}

func TestFetchAnnouncementFallsBackToCache(t *testing.T) {
	cache := t.TempDir()
	const body = "# 公告\n欢迎使用"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	got, err := FetchAnnouncement(context.Background(), net.New(1), cache, srv.URL+"/announcement.md")
	if err != nil {
		t.Fatalf("FetchAnnouncement: %v", err)
	}
	if got != body {
		t.Fatalf("got = %q", got)
	}

	srv.Close()
	got, err = FetchAnnouncement(context.Background(), net.New(1), cache, srv.URL+"/announcement.md")
	if err != nil {
		t.Fatalf("回退缓存失败: %v", err)
	}
	if got != body {
		t.Fatalf("缓存内容 = %q", got)
	}
}

func TestFetchAnnouncementUnconfigured(t *testing.T) {
	_, err := FetchAnnouncement(context.Background(), net.New(1), t.TempDir(), "")
	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v，应返回 ErrNotConfigured", err)
	}
}

func TestFetchAnnouncementCachePath(t *testing.T) {
	cache := t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("new"))
	}))
	defer srv.Close()
	if _, err := FetchAnnouncement(context.Background(), net.New(1), cache, srv.URL); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cache, "announcement.txt")); err != nil {
		t.Fatalf("公告未写入缓存: %v", err)
	}
}

func TestCheckChannelDevUsesDevSource(t *testing.T) {
	pkg := []byte("dev update package")
	srv := feedServer(t, pkg, nil)
	c := NewChecker(event.NewBus(), net.New(1), t.TempDir(), "")
	c.Configure("", srv.URL+"/feed.json", ChannelDev, "", "0.1.0")

	info, err := c.Check(context.Background())
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if info.Version != "0.2.0" {
		t.Fatalf("version = %q, want 0.2.0", info.Version)
	}
}
