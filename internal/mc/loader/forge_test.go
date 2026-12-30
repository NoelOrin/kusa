package loader

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/config"
)

const (
	forgeOfficialURL = "https://files.minecraftforge.net/maven/net/minecraftforge/forge/index_1.20.4.html"
	forgeMirrorURL   = "https://bmclapi2.bangbang93.com/forge/minecraft/1.20.4"
)

func forgeBMCLJSON(t *testing.T) string {
	t.Helper()
	return mustJSON(t, []map[string]any{
		{
			"version":  "49.0.3",
			"modified": "2023-12-07T11:52:19.000Z",
			"files": []map[string]string{
				{"format": "jar", "category": "installer", "hash": "aaa"},
				{"format": "zip", "category": "universal", "hash": "u1"},
			},
		},
		{
			"version":  "49.0.30",
			"modified": "2024-01-01T00:00:00.000Z",
			"files": []map[string]string{
				{"format": "zip", "category": "universal", "hash": "u2"},
				{"format": "jar", "category": "installer", "hash": "bbb"},
			},
		},
	})
}

func forgeOfficialHTML(t *testing.T) string {
	t.Helper()
	segment := func(version, hash string, recommended bool) string {
		promo := ""
		if recommended {
			promo = `<i class="promo-latest promo-recommended fa"></i>`
		}
		return `<td class="download-version">` + "\n " + version + "\n" + promo + `</td>` +
			`<td class="download-time" title="2026-10-14 20:47:16">2026-10-14</td>` +
			`<td><a href="https://maven.minecraftforge.net/net/minecraftforge/forge/1.20.4-` + version + `-installer.jar"><i class="fa download-classifier classifier-installer"></i> Installer</a>` +
			`<div class="info-tooltip"><strong>MD5:</strong> ` + hash + `</div></td>`
	}
	return `<table>` + segment("49.2.13", "3f32", true) + segment("49.0.30", "abcdef", false) + `</table>`
}

func TestForgeBMCLAPIVersions(t *testing.T) {
	fetcher := newFakeFetcher()
	fetcher.on(forgeMirrorURL, forgeBMCLJSON(t))
	registry := NewRegistry(fetcher, config.Launcher{})
	entries, err := registry.Versions(context.Background(), Forge, "1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	if entries[0].Version != "49.0.30" || entries[1].Version != "49.0.3" {
		t.Fatalf("应按版本倒序: %+v", entries)
	}
	if entries[0].Category != "installer" || entries[0].SHA1 != "bbb" {
		t.Fatalf("installer 优先级/哈希错误: %+v", entries[0])
	}
	if entries[0].ReleaseTime != "2024-01-01T00:00:00Z" {
		t.Fatalf("ReleaseTime = %q", entries[0].ReleaseTime)
	}
	wantURL := "https://bmclapi2.bangbang93.com/maven/net/minecraftforge/forge/1.20.4-49.0.30/forge-1.20.4-49.0.30-installer.jar"
	if entries[0].URL != wantURL || entries[0].InstallerJarURL != wantURL {
		t.Fatalf("URL = %q / %q, want %q", entries[0].URL, entries[0].InstallerJarURL, wantURL)
	}
}

func TestForgeOfficialHTMLVersions(t *testing.T) {
	fetcher := newFakeFetcher()
	fetcher.on(forgeOfficialURL, forgeOfficialHTML(t))
	registry := NewRegistry(fetcher, config.Launcher{PreferMojang: true})
	entries, err := registry.Versions(context.Background(), Forge, "1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	if entries[0].Version != "49.2.13" || entries[1].Version != "49.0.30" {
		t.Fatalf("应按版本倒序: %+v", entries)
	}
	if !entries[0].Recommended || entries[1].Recommended {
		t.Fatalf("推荐标记错误: %+v", entries)
	}
	if entries[0].SHA1 != "3f32" || entries[0].Category != "installer" {
		t.Fatalf("条目解析错误: %+v", entries[0])
	}
	if entries[0].ReleaseTime != "2026-10-14T20:47:16Z" {
		t.Fatalf("ReleaseTime = %q", entries[0].ReleaseTime)
	}
	wantURL := "https://files.minecraftforge.net/maven/net/minecraftforge/forge/1.20.4-49.2.13/forge-1.20.4-49.2.13-installer.jar"
	if entries[0].URL != wantURL {
		t.Fatalf("URL = %q, want %q", entries[0].URL, wantURL)
	}
}

func TestForgeSourceFallback(t *testing.T) {
	fetcher := newFakeFetcher()
	fetcher.on(forgeOfficialURL, forgeOfficialHTML(t))
	fetcher.onErr(forgeMirrorURL, errors.New("mirror down"))
	registry := NewRegistry(fetcher, config.Launcher{})
	entries, err := registry.Versions(context.Background(), Forge, "1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	if entries[0].Version != "49.2.13" {
		t.Fatalf("回退官方源失败: %+v", entries[0])
	}
	calls := fetcher.Calls()
	if len(calls) < 2 || calls[0] != forgeMirrorURL || calls[1] != forgeOfficialURL {
		t.Fatalf("默认应镜像优先再回退官方: %v", calls)
	}
}

func TestForgeResolveInstallerProfile(t *testing.T) {
	fetcher := newFakeFetcher()
	fetcher.on(forgeMirrorURL, forgeBMCLJSON(t))
	registry := NewRegistry(fetcher, config.Launcher{})
	gameDir := t.TempDir()
	cacheDir := t.TempDir()
	profile, err := registry.Resolve(context.Background(), Spec{Kind: Forge, GameVersion: "1.20.4"}, ResolveOptions{
		GameDir:  gameDir,
		CacheDir: cacheDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if profile.VersionID != "1.20.4-forge-49.0.30" {
		t.Fatalf("VersionID = %q", profile.VersionID)
	}
	if profile.LoaderVersion != "49.0.30" || len(profile.Artifacts) != 1 || len(profile.Steps) != 1 {
		t.Fatalf("profile = %+v", profile)
	}
	artifact := profile.Artifacts[0]
	if artifact.Dest != filepath.Join(cacheDir, "installers", "forge-1.20.4-49.0.30-installer.jar") {
		t.Fatalf("Dest = %q", artifact.Dest)
	}
	if artifact.URL != "https://bmclapi2.bangbang93.com/maven/net/minecraftforge/forge/1.20.4-49.0.30/forge-1.20.4-49.0.30-installer.jar" {
		t.Fatalf("URL = %q", artifact.URL)
	}
	if len(artifact.Mirrors) != 1 || artifact.Mirrors[0] != "https://files.minecraftforge.net/maven/net/minecraftforge/forge/1.20.4-49.0.30/forge-1.20.4-49.0.30-installer.jar" {
		t.Fatalf("Mirrors = %v", artifact.Mirrors)
	}
	step := profile.Steps[0]
	if len(step.Args) != 2 || step.Args[0] != "--installClient" || step.Args[1] != gameDir {
		t.Fatalf("Args = %v", step.Args)
	}
	if step.WorkDir != gameDir {
		t.Fatalf("WorkDir = %q", step.WorkDir)
	}
	wantManifest := filepath.Join(gameDir, "versions", "1.20.4-forge-49.0.30", "1.20.4-forge-49.0.30.json")
	if step.ExpectManifest != wantManifest {
		t.Fatalf("ExpectManifest = %q, want %q", step.ExpectManifest, wantManifest)
	}
	if step.Jar.Dest != artifact.Dest {
		t.Fatalf("Jar 应与 Artifacts[0] 一致")
	}

	// 显式版本（含游戏前缀）也能解析。
	profile, err = registry.Resolve(context.Background(), Spec{Kind: Forge, GameVersion: "1.20.4", LoaderVersion: "1.20.4-49.0.3"}, ResolveOptions{GameDir: gameDir, CacheDir: cacheDir})
	if err != nil {
		t.Fatal(err)
	}
	if profile.LoaderVersion != "49.0.3" {
		t.Fatalf("LoaderVersion = %q", profile.LoaderVersion)
	}
}

func TestForgeResolveErrors(t *testing.T) {
	fetcher := newFakeFetcher()
	fetcher.on(forgeMirrorURL, forgeBMCLJSON(t))
	registry := NewRegistry(fetcher, config.Launcher{})
	_, err := registry.Resolve(context.Background(), Spec{Kind: Forge, GameVersion: "1.20.4", LoaderVersion: "9.9.9"}, ResolveOptions{GameDir: t.TempDir(), CacheDir: t.TempDir()})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("应返回 ErrNotFound, got %v", err)
	}
	_, err = registry.Resolve(context.Background(), Spec{Kind: Forge, GameVersion: "1.20.4"}, ResolveOptions{})
	if err == nil || !strings.Contains(err.Error(), "GameDir") {
		t.Fatalf("缺少路径应报错, got %v", err)
	}

	legacy := newFakeFetcher()
	legacy.on(forgeMirrorURL, mustJSON(t, []map[string]any{{
		"version":  "14.23.5.2859",
		"modified": "2020-01-01T00:00:00.000Z",
		"files":    []map[string]string{{"format": "zip", "category": "universal", "hash": "u"}},
	}}))
	legacyRegistry := NewRegistry(legacy, config.Launcher{})
	_, err = legacyRegistry.Resolve(context.Background(), Spec{Kind: Forge, GameVersion: "1.20.4"}, ResolveOptions{GameDir: t.TempDir(), CacheDir: t.TempDir()})
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("非 installer 产物应返回 ErrUnsupported, got %v", err)
	}
}

func TestForgeBranchAndSpecialVersions(t *testing.T) {
	if got := normalizeForgeBranch("1.7.10", "10.13.4.1614", ""); got != "1.7.10" {
		t.Fatalf("branch = %q", got)
	}
	if got := normalizeForgeBranch("1.8.9", "11.15.1.2318", ""); got != "1.8.9" {
		t.Fatalf("branch = %q", got)
	}
	entry := Entry{GameVersion: "1.7.10", Version: "10.13.4.1614", Branch: "1.7.10", Category: "installer"}
	if got := forgeFileVersion(entry); got != "10.13.4.1614-1.7.10" {
		t.Fatalf("fileVersion = %q", got)
	}
}
