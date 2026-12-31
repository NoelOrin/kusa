package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestVersionViewsAreCachedAndInvalidatedOnListChange(t *testing.T) {
	s := testState(PageDownloadInstall)
	s.MinecraftVersions = []VersionOptionView{
		{ID: "1.20.4", Type: "release", ReleaseTime: "2024-04-23T10:00:00Z"},
		{ID: "1.20.5", Type: "release", ReleaseTime: "2024-05-01T10:00:00Z"},
		{ID: "24w03a", Type: "snapshot", ReleaseTime: "2025-01-17T10:00:00Z"},
	}
	options := s.versionSelectOptions()
	release := s.installVersionsByCategory()["release"]
	forge := s.loaderGameVersions("forge")
	if len(release) != 2 || release[0].ID != "1.20.5" {
		t.Fatalf("release = %+v", release)
	}
	if len(forge) != 2 || forge[0].ID != "1.20.5" || forge[1].ID != "1.20.4" {
		t.Fatalf("forge versions = %+v", forge)
	}
	if &s.versionSelectOptions()[0] != &options[0] {
		t.Fatal("versionSelectOptions 应复用缓存切片")
	}
	if &s.loaderGameVersions("forge")[0] != &forge[0] {
		t.Fatal("loaderGameVersions 应复用缓存切片")
	}

	// 清单替换后缓存失效，派生视图跟随新清单重建。
	s.MinecraftVersions = []VersionOptionView{
		{ID: "1.21", Type: "release", ReleaseTime: "2025-06-01T10:00:00Z"},
	}
	if got := s.versionSelectOptions(); len(got) != 1 || got[0].Value != "1.21" {
		t.Fatalf("options after change = %+v", got)
	}
	if got := s.installVersionsByCategory()["release"]; len(got) != 1 || got[0].ID != "1.21" {
		t.Fatalf("release after change = %+v", got)
	}
	if got := s.loaderGameVersions("forge"); len(got) != 1 || got[0].ID != "1.21" {
		t.Fatalf("forge versions after change = %+v", got)
	}
}

func TestFrameTokensReuseWithinFrame(t *testing.T) {
	var same bool
	tt := ui.NewTester(func(c *ui.Context) {
		tk := beginFrameTokens(c)
		same = tokens(c) == tk
	}, 320, 200)
	tt.Frame()
	if !same {
		t.Fatal("tokens(c) 应返回当前帧缓存的 token")
	}
}
