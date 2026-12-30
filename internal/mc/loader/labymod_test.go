package loader

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/config"
)

const (
	labyProdLatestURL = "https://releases.r2.labymod.net/api/v1/manifest/production/latest.json"
	labySnapLatestURL = "https://releases.r2.labymod.net/api/v1/manifest/snapshot/latest.json"
	labyProdManifest  = "https://releases.r2.labymod.net/api/v1/download/manifest/labymod4/production/1.20.4/ff02b0f3.json"
	labySnapManifest  = "https://releases.r2.labymod.net/api/v1/download/manifest/labymod4/snapshot/1.20.4/754f3857.json"
)

func labyLatestFixture(t *testing.T) (string, string) {
	t.Helper()
	prod := mustJSON(t, map[string]any{
		"labyModVersion":  "51.7",
		"commitReference": "ff02b0f3",
		"releaseTime":     1797872845833,
		"minecraftVersions": []map[string]string{
			{"version": "1.20.4"},
		},
	})
	snap := mustJSON(t, map[string]any{
		"labyModVersion":  "51.7",
		"commitReference": "754f3857",
		"releaseTime":     1797745235134,
		"minecraftVersions": []map[string]string{
			{"version": "1.20.4"},
		},
	})
	return prod, snap
}

func labyManifestFixture(t *testing.T) string {
	t.Helper()
	return mustJSON(t, map[string]any{
		"id":        "1.20.4",
		"mainClass": "net.minecraft.launchwrapper.Launch",
		"libraries": []any{},
	})
}

func TestLabyModVersions(t *testing.T) {
	fetcher := newFakeFetcher()
	prod, snap := labyLatestFixture(t)
	fetcher.on(labyProdLatestURL, prod)
	fetcher.on(labySnapLatestURL, snap)
	registry := NewRegistry(fetcher, config.Launcher{})
	entries, err := registry.Versions(context.Background(), LabyMod, "1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %+v", entries)
	}
	if entries[0].Version != "ff02b0f3" || entries[0].ReleaseType != "stable" || entries[0].DisplayName != "51.7" {
		t.Fatalf("production entry = %+v", entries[0])
	}
	if entries[1].Version != "754f3857" || entries[1].ReleaseType != "snapshot" {
		t.Fatalf("snapshot entry = %+v", entries[1])
	}
	if entries[0].ReleaseTime != "2026-12-21T17:07:25Z" {
		t.Fatalf("ReleaseTime = %q", entries[0].ReleaseTime)
	}
	if _, err := registry.Versions(context.Background(), LabyMod, "1.19.2"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("应返回 ErrNotFound, got %v", err)
	}
}

func TestLabyModResolve(t *testing.T) {
	fetcher := newFakeFetcher()
	prod, snap := labyLatestFixture(t)
	fetcher.on(labyProdLatestURL, prod)
	fetcher.on(labySnapLatestURL, snap)
	fetcher.on(labyProdManifest, labyManifestFixture(t))
	fetcher.on(labySnapManifest, labyManifestFixture(t))
	registry := NewRegistry(fetcher, config.Launcher{})
	profile, err := registry.Resolve(context.Background(), Spec{Kind: LabyMod, GameVersion: "1.20.4"}, ResolveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if profile.VersionID != "labymod-ff02b0f3-1.20.4" || profile.LoaderVersion != "ff02b0f3" {
		t.Fatalf("profile = %+v", profile)
	}
	var manifest map[string]any
	if err := json.Unmarshal(profile.ManifestJSON, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest["id"] != "labymod-ff02b0f3-1.20.4" {
		t.Fatalf("manifest id = %v", manifest["id"])
	}
	if manifest["mainClass"] != "net.minecraft.launchwrapper.Launch" {
		t.Fatalf("mainClass = %v", manifest["mainClass"])
	}
	if len(profile.Steps) != 0 || len(profile.Artifacts) != 0 {
		t.Fatalf("LabyMod 应直出清单: %+v", profile)
	}

	snapshotProfile, err := registry.Resolve(context.Background(), Spec{Kind: LabyMod, GameVersion: "1.20.4", LoaderVersion: "754f3857"}, ResolveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if snapshotProfile.VersionID != "labymod-754f3857-1.20.4" {
		t.Fatalf("snapshot VersionID = %q", snapshotProfile.VersionID)
	}

	_, err = registry.Resolve(context.Background(), Spec{Kind: LabyMod, GameVersion: "1.20.4", LoaderVersion: "00000000"}, ResolveOptions{})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("应返回 ErrNotFound, got %v", err)
	}
}

func TestLabyModInvalidManifest(t *testing.T) {
	fetcher := newFakeFetcher()
	prod, snap := labyLatestFixture(t)
	fetcher.on(labyProdLatestURL, prod)
	fetcher.on(labySnapLatestURL, snap)
	fetcher.on(labyProdManifest, mustJSON(t, map[string]any{"id": "1.20.4"}))
	registry := NewRegistry(fetcher, config.Launcher{})
	_, err := registry.Resolve(context.Background(), Spec{Kind: LabyMod, GameVersion: "1.20.4"}, ResolveOptions{})
	if !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("缺少 mainClass 应返回 ErrInvalidProfile, got %v", err)
	}
	if !strings.Contains(err.Error(), "mainClass") {
		t.Fatalf("错误信息应说明 mainClass: %v", err)
	}
}
