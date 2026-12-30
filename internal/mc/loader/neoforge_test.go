package loader

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/NoelOrin/kusa/internal/config"
)

const (
	neoOfficialLatestURL = "https://maven.neoforged.net/api/maven/versions/releases/net/neoforged/neoforge"
	neoOfficialLegacyURL = "https://maven.neoforged.net/api/maven/versions/releases/net/neoforged/forge"
	neoMirrorLatestURL   = "https://bmclapi2.bangbang93.com/neoforge/meta/api/maven/details/releases/net/neoforged/neoforge"
	neoMirrorLegacyURL   = "https://bmclapi2.bangbang93.com/neoforge/meta/api/maven/details/releases/net/neoforged/forge"
)

func neoOfficialFixture(t *testing.T) (string, string) {
	t.Helper()
	latest := mustJSON(t, map[string]any{"versions": []string{"20.4.100", "20.4.30-beta", "47.1.82"}})
	legacy := mustJSON(t, map[string]any{"versions": []string{"1.20.1-47.1.99"}})
	return latest, legacy
}

func neoMirrorFixture(t *testing.T) (string, string) {
	t.Helper()
	latest := mustJSON(t, map[string]any{"files": []map[string]string{
		{"name": "20.4.100", "type": "DIRECTORY"},
		{"name": "20.4.30-beta", "type": "DIRECTORY"},
		{"name": "47.1.82", "type": "DIRECTORY"},
	}})
	legacy := mustJSON(t, map[string]any{"files": []map[string]string{
		{"name": "1.20.1-47.1.99", "type": "DIRECTORY"},
	}})
	return latest, legacy
}

func TestNeoForgeOfficialVersions(t *testing.T) {
	fetcher := newFakeFetcher()
	latest, legacy := neoOfficialFixture(t)
	fetcher.on(neoOfficialLatestURL, latest)
	fetcher.on(neoOfficialLegacyURL, legacy)
	registry := NewRegistry(fetcher, config.Launcher{PreferMojang: true})
	entries, err := registry.Versions(context.Background(), NeoForge, "1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2: %+v", len(entries), entries)
	}
	if entries[0].Version != "20.4.100" || entries[0].ReleaseType != "stable" {
		t.Fatalf("entries[0] = %+v", entries[0])
	}
	if entries[1].Version != "20.4.30-beta" || entries[1].ReleaseType != "beta" {
		t.Fatalf("entries[1] = %+v", entries[1])
	}
	legacyEntries, err := registry.Versions(context.Background(), NeoForge, "1.20.1")
	if err != nil {
		t.Fatal(err)
	}
	if len(legacyEntries) != 1 || legacyEntries[0].Version != "47.1.99" {
		t.Fatalf("legacy entries = %+v", legacyEntries)
	}
	wantURL := "https://maven.neoforged.net/releases/net/neoforged/forge/1.20.1-47.1.99/forge-1.20.1-47.1.99-installer.jar"
	if legacyEntries[0].URL != wantURL {
		t.Fatalf("legacy URL = %q, want %q", legacyEntries[0].URL, wantURL)
	}
}

func TestNeoForgeMirrorVersionsAndFallback(t *testing.T) {
	fetcher := newFakeFetcher()
	latest, legacy := neoMirrorFixture(t)
	fetcher.on(neoMirrorLatestURL, latest)
	fetcher.on(neoMirrorLegacyURL, legacy)
	fetcher.onErr(neoOfficialLatestURL, errors.New("official down"))
	registry := NewRegistry(fetcher, config.Launcher{})
	entries, err := registry.Versions(context.Background(), NeoForge, "1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Version != "20.4.100" {
		t.Fatalf("entries = %+v", entries)
	}
	calls := fetcher.Calls()
	if calls[0] != neoMirrorLatestURL {
		t.Fatalf("默认应镜像优先: %v", calls)
	}
	wantURL := "https://bmclapi2.bangbang93.com/maven/net/neoforged/neoforge/20.4.100/neoforge-20.4.100-installer.jar"
	if entries[0].URL != wantURL {
		t.Fatalf("URL = %q, want %q", entries[0].URL, wantURL)
	}
	_, err = registry.Versions(context.Background(), NeoForge, "1.19.2")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("无版本应返回 ErrNotFound, got %v", err)
	}
}

func TestNeoForgeResolve(t *testing.T) {
	fetcher := newFakeFetcher()
	latest, legacy := neoOfficialFixture(t)
	fetcher.on(neoOfficialLatestURL, latest)
	fetcher.on(neoOfficialLegacyURL, legacy)
	registry := NewRegistry(fetcher, config.Launcher{PreferMojang: true})
	gameDir := t.TempDir()
	cacheDir := t.TempDir()
	profile, err := registry.Resolve(context.Background(), Spec{Kind: NeoForge, GameVersion: "1.20.4"}, ResolveOptions{GameDir: gameDir, CacheDir: cacheDir})
	if err != nil {
		t.Fatal(err)
	}
	if profile.VersionID != "neoforge-20.4.100" || profile.LoaderVersion != "20.4.100" {
		t.Fatalf("profile = %+v", profile)
	}
	if len(profile.Artifacts) != 1 || len(profile.Steps) != 1 {
		t.Fatalf("profile = %+v", profile)
	}
	artifact := profile.Artifacts[0]
	if artifact.URL != "https://maven.neoforged.net/releases/net/neoforged/neoforge/20.4.100/neoforge-20.4.100-installer.jar" {
		t.Fatalf("URL = %q", artifact.URL)
	}
	if len(artifact.Mirrors) != 1 || artifact.Mirrors[0] != "https://bmclapi2.bangbang93.com/maven/net/neoforged/neoforge/20.4.100/neoforge-20.4.100-installer.jar" {
		t.Fatalf("Mirrors = %v", artifact.Mirrors)
	}
	if artifact.Dest != filepath.Join(cacheDir, "installers", "neoforge-20.4.100-installer.jar") {
		t.Fatalf("Dest = %q", artifact.Dest)
	}
	step := profile.Steps[0]
	if len(step.Args) != 2 || step.Args[0] != "--installClient" || step.Args[1] != gameDir {
		t.Fatalf("Args = %v", step.Args)
	}
	if step.ExpectManifest != filepath.Join(gameDir, "versions", "neoforge-20.4.100", "neoforge-20.4.100.json") {
		t.Fatalf("ExpectManifest = %q", step.ExpectManifest)
	}

	beta, err := registry.Resolve(context.Background(), Spec{Kind: NeoForge, GameVersion: "1.20.4", LoaderVersion: "20.4.30-beta"}, ResolveOptions{GameDir: gameDir, CacheDir: cacheDir})
	if err != nil {
		t.Fatal(err)
	}
	if beta.VersionID != "neoforge-20.4.30-beta" {
		t.Fatalf("beta VersionID = %q", beta.VersionID)
	}
	_, err = registry.Resolve(context.Background(), Spec{Kind: NeoForge, GameVersion: "1.20.4", LoaderVersion: "9.9.9"}, ResolveOptions{GameDir: gameDir, CacheDir: cacheDir})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("应返回 ErrNotFound, got %v", err)
	}
}
