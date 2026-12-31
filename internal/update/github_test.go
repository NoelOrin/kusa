package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/net"
)

func githubTestServer(t *testing.T, releases []githubRelease) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/NoelOrin/kusa/releases" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("per_page") != "100" {
			t.Errorf("per_page = %q", r.URL.Query().Get("per_page"))
		}
		if r.Header.Get("User-Agent") == "" {
			t.Errorf("缺少 User-Agent")
		}
		body, err := json.Marshal(releases)
		if err != nil {
			t.Errorf("marshal releases: %v", err)
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func githubFixtureReleases() []githubRelease {
	sha := strings.Repeat("a", 64)
	alpha := githubRelease{
		TagName: "v0.1.0-alpha.4", Prerelease: true, Body: "alpha notes",
		PublishedAt: time.Unix(1700000100, 0).UTC(),
		Assets: []githubAsset{{
			Name: "kusa-0.1.0-alpha.4-darwin-arm64.dmg", BrowserDownloadURL: "https://example.com/kusa-0.1.0-alpha.4-darwin-arm64.dmg",
			Digest: "sha256:" + sha,
		}},
	}
	stable := githubRelease{
		TagName: "v0.2.0", Body: "stable notes",
		PublishedAt: time.Unix(1700000200, 0).UTC(),
		Assets: []githubAsset{{
			Name: "kusa-0.2.0-darwin-arm64.dmg", BrowserDownloadURL: "https://example.com/kusa-0.2.0-darwin-arm64.dmg",
			Digest: "sha256:" + sha,
		}},
	}
	draft := githubRelease{
		TagName: "v9.9.9", Draft: true,
		Assets: stable.Assets,
	}
	return []githubRelease{draft, alpha, stable}
}

func newGitHubChecker(t *testing.T, srv *httptest.Server, channel, currentVersion string) (*Checker, *event.Bus) {
	t.Helper()
	bus := event.NewBus()
	c := NewChecker(bus, net.New(1), t.TempDir(), "")
	c.Configure("", "", channel, "", currentVersion)
	c.GitHubAPI = srv.URL
	c.platformOS, c.platformArch = "darwin", "arm64"
	return c, bus
}

func TestCheckBuiltinGitHubStable(t *testing.T) {
	srv := githubTestServer(t, githubFixtureReleases())
	c, bus := newGitHubChecker(t, srv, ChannelStable, "0.1.0")
	count := 0
	bus.Subscribe(event.TopicUpdateAvailable, func(any) { count++ })

	info, err := c.Check(context.Background())
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	sha := strings.Repeat("a", 64)
	if info.Version != "0.2.0" || info.URL != "https://example.com/kusa-0.2.0-darwin-arm64.dmg" ||
		info.SHA256 != sha || info.Notes != "stable notes" || info.PublishedAt != 1700000200 {
		t.Fatalf("info = %+v", info)
	}
	if count != 1 {
		t.Fatalf("发布了 %d 次 update.available，want 1", count)
	}
}

func TestCheckBuiltinGitHubDevUsesPrerelease(t *testing.T) {
	srv := githubTestServer(t, githubFixtureReleases())
	c, _ := newGitHubChecker(t, srv, ChannelDev, "0.1.0-alpha.1")

	info, err := c.Check(context.Background())
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if info.Version != "0.1.0-alpha.4" || info.URL != "https://example.com/kusa-0.1.0-alpha.4-darwin-arm64.dmg" || info.Notes != "alpha notes" {
		t.Fatalf("info = %+v", info)
	}
}

func TestCheckBuiltinGitHubNoNewerVersion(t *testing.T) {
	releases := githubFixtureReleases()
	// 仅保留预发布版本，stable 渠道应无更新。
	srv := githubTestServer(t, []githubRelease{releases[1]})
	c, bus := newGitHubChecker(t, srv, ChannelStable, "0.1.0")
	count := 0
	bus.Subscribe(event.TopicUpdateAvailable, func(any) { count++ })

	info, err := c.Check(context.Background())
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if info.Version != "" || count != 0 {
		t.Fatalf("info = %+v count=%d，应无更新", info, count)
	}
}

func TestCheckBuiltinGitHubMissingPlatformAsset(t *testing.T) {
	srv := githubTestServer(t, []githubRelease{{
		TagName: "v0.2.0",
		Assets: []githubAsset{{
			Name: "kusa-0.2.0-windows-amd64.exe", BrowserDownloadURL: "https://example.com/kusa-0.2.0-windows-amd64.exe",
			Digest: "sha256:" + strings.Repeat("b", 64),
		}},
	}})
	c, _ := newGitHubChecker(t, srv, ChannelStable, "0.1.0")
	if _, err := c.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "未提供") {
		t.Fatalf("err = %v，应提示缺少当前平台安装包", err)
	}
}

func TestCheckBuiltinGitHubSkipsWithoutCurrentVersion(t *testing.T) {
	c := NewChecker(event.NewBus(), net.New(1), t.TempDir(), "")
	c.GitHubAPI = "http://127.0.0.1:1"
	info, err := c.Check(context.Background())
	if err != nil || info.Version != "" {
		t.Fatalf("info = %+v err = %v，未知当前版本时应直接跳过", info, err)
	}
}
