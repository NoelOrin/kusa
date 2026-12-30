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
	fabricListOfficialURL = "https://meta.fabricmc.net/v2/versions/loader/1.20.4"
	fabricListMirrorURL   = "https://bmclapi2.bangbang93.com/fabric-meta/v2/versions/loader/1.20.4"
	fabricProfileOfficial = "https://meta.fabricmc.net/v2/versions/loader/1.20.4/0.16.0/profile/json"
	fabricProfileMirror   = "https://bmclapi2.bangbang93.com/fabric-meta/v2/versions/loader/1.20.4/0.16.0/profile/json"
)

func fabricListJSON(t *testing.T) string {
	t.Helper()
	return mustJSON(t, []map[string]any{
		{"loader": map[string]any{"version": "0.16.0", "stable": true}},
		{"loader": map[string]any{"version": "0.15.9", "stable": false}},
	})
}

func fabricProfileJSON(t *testing.T) string {
	t.Helper()
	return mustJSON(t, map[string]any{
		"id":           "fabric-loader-0.16.0-1.20.4",
		"inheritsFrom": "1.20.4",
		"mainClass":    "net.fabricmc.loader.impl.launch.knot.KnotClient",
	})
}

func TestFabricVersionsAndResolve(t *testing.T) {
	fetcher := newFakeFetcher()
	fetcher.on(fabricListMirrorURL, fabricListJSON(t))
	fetcher.on(fabricProfileMirror, fabricProfileJSON(t))
	registry := NewRegistry(fetcher, config.Launcher{})

	entries, err := registry.Versions(context.Background(), Fabric, "1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	if entries[0].Version != "0.16.0" || entries[0].ReleaseType != "stable" {
		t.Fatalf("entries[0] = %+v", entries[0])
	}
	if entries[1].Version != "0.15.9" || entries[1].ReleaseType != "beta" {
		t.Fatalf("entries[1] = %+v", entries[1])
	}
	calls := fetcher.Calls()
	if len(calls) == 0 || calls[0] != fabricListMirrorURL {
		t.Fatalf("默认应优先镜像源，调用顺序: %v", calls)
	}

	profile, err := registry.Resolve(context.Background(), Spec{Kind: Fabric, GameVersion: "1.20.4"}, ResolveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if profile.VersionID != "fabric-loader-0.16.0-1.20.4" {
		t.Fatalf("VersionID = %q", profile.VersionID)
	}
	if profile.LoaderVersion != "0.16.0" || profile.GameVersion != "1.20.4" {
		t.Fatalf("profile = %+v", profile)
	}
	var manifest map[string]any
	if err := json.Unmarshal(profile.ManifestJSON, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest["id"] != "fabric-loader-0.16.0-1.20.4" {
		t.Fatalf("manifest id = %v", manifest["id"])
	}
}

func TestFabricResolveExplicitAndNotFound(t *testing.T) {
	fetcher := newFakeFetcher()
	fetcher.on(fabricListMirrorURL, fabricListJSON(t))
	fetcher.on("https://bmclapi2.bangbang93.com/fabric-meta/v2/versions/loader/1.20.4/0.15.9/profile/json", mustJSON(t, map[string]any{
		"id":           "fabric-loader-0.15.9-1.20.4",
		"inheritsFrom": "1.20.4",
		"mainClass":    "net.fabricmc.loader.impl.launch.knot.KnotClient",
	}))
	registry := NewRegistry(fetcher, config.Launcher{})
	profile, err := registry.Resolve(context.Background(), Spec{Kind: Fabric, GameVersion: "1.20.4", LoaderVersion: "0.15.9"}, ResolveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if profile.VersionID != "fabric-loader-0.15.9-1.20.4" {
		t.Fatalf("VersionID = %q", profile.VersionID)
	}
	_, err = registry.Resolve(context.Background(), Spec{Kind: Fabric, GameVersion: "1.20.4", LoaderVersion: "9.9.9"}, ResolveOptions{})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("未知版本应返回 ErrNotFound, got %v", err)
	}
}

func TestFabricPreferMojangOrderAndFallback(t *testing.T) {
	fetcher := newFakeFetcher()
	fetcher.onErr(fabricListOfficialURL, errors.New("official down"))
	fetcher.on(fabricListMirrorURL, fabricListJSON(t))
	fetcher.onErr(fabricProfileOfficial, errors.New("official down"))
	fetcher.on(fabricProfileMirror, fabricProfileJSON(t))
	registry := NewRegistry(fetcher, config.Launcher{PreferMojang: true})
	if _, err := registry.Versions(context.Background(), Fabric, "1.20.4"); err != nil {
		t.Fatal(err)
	}
	calls := fetcher.Calls()
	if len(calls) < 2 || calls[0] != fabricListOfficialURL || calls[1] != fabricListMirrorURL {
		t.Fatalf("官方失败后应回退镜像: %v", calls)
	}
	fetcher.ResetCalls()
	if _, err := registry.Resolve(context.Background(), Spec{Kind: Fabric, GameVersion: "1.20.4"}, ResolveOptions{}); err != nil {
		t.Fatal(err)
	}
	calls = fetcher.Calls()
	if calls[len(calls)-2] != fabricProfileOfficial || calls[len(calls)-1] != fabricProfileMirror {
		t.Fatalf("profile 应官方优先再回退镜像: %v", calls)
	}
}

func TestFabricInvalidProfile(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"非法 JSON", "not-json"},
		{"缺少 id", mustJSON(t, map[string]any{"inheritsFrom": "1.20.4", "mainClass": "m"})},
		{"inheritsFrom 不匹配", mustJSON(t, map[string]any{"id": "x", "inheritsFrom": "1.19.4", "mainClass": "m"})},
		{"缺少 mainClass", mustJSON(t, map[string]any{"id": "x", "inheritsFrom": "1.20.4"})},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fetcher := newFakeFetcher()
			fetcher.on(fabricListMirrorURL, fabricListJSON(t))
			fetcher.on(fabricProfileMirror, c.body)
			registry := NewRegistry(fetcher, config.Launcher{})
			_, err := registry.Resolve(context.Background(), Spec{Kind: Fabric, GameVersion: "1.20.4"}, ResolveOptions{})
			if !errors.Is(err, ErrInvalidProfile) {
				t.Fatalf("应返回 ErrInvalidProfile, got %v", err)
			}
		})
	}
}

func TestLegacyFabric(t *testing.T) {
	fetcher := newFakeFetcher()
	listURL := "https://meta.legacyfabric.net/v2/versions/loader/1.8.9"
	profileURL := "https://meta.legacyfabric.net/v2/versions/loader/1.8.9/0.16.0/profile/json"
	fetcher.on(listURL, fabricListJSON(t))
	fetcher.on(profileURL, mustJSON(t, map[string]any{
		"id":           "legacy-fabric-loader-0.16.0-1.8.9",
		"inheritsFrom": "1.8.9",
		"mainClass":    "net.fabricmc.loader.impl.launch.knot.KnotClient",
	}))
	registry := NewRegistry(fetcher, config.Launcher{})
	profile, err := registry.Resolve(context.Background(), Spec{Kind: LegacyFabric, GameVersion: "1.8.9"}, ResolveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if profile.VersionID != "legacy-fabric-loader-0.16.0-1.8.9" {
		t.Fatalf("VersionID = %q", profile.VersionID)
	}
	for _, call := range fetcher.Calls() {
		if strings.Contains(call, "bmclapi") {
			t.Fatalf("LegacyFabric 不应请求 BMCLAPI: %s", call)
		}
	}
	_, err = registry.Versions(context.Background(), LegacyFabric, "1.13.2")
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf(">1.12.2 应返回 ErrUnsupported, got %v", err)
	}
	_, err = registry.Resolve(context.Background(), Spec{Kind: LegacyFabric, GameVersion: "1.13.2"}, ResolveOptions{})
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Resolve >1.12.2 应返回 ErrUnsupported, got %v", err)
	}
}
