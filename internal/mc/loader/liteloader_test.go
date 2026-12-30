package loader

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/NoelOrin/kusa/internal/config"
)

const (
	liteOfficialURL = "https://dl.liteloader.com/versions/versions.json"
	liteMirrorURL   = "https://bmclapi2.bangbang93.com/maven/com/mumfrey/liteloader/versions.json"
)

func liteVersionsJSON(t *testing.T) string {
	t.Helper()
	return mustJSON(t, map[string]any{
		"versions": map[string]any{
			"1.12.2": map[string]any{
				"artefacts": map[string]any{
					"com.mumfrey:liteloader": map[string]any{
						"latest": map[string]any{
							"version":    "1.12.2-SNAPSHOT",
							"stream":     "release",
							"md5":        "abc",
							"timestamp":  1500000000,
							"tweakClass": "com.mumfrey.liteloader.launch.LiteLoaderTweaker",
							"libraries":  []map[string]string{{"name": "com.example:lib:1.0"}},
						},
					},
				},
			},
			"1.7.10": map[string]any{
				"artefacts": map[string]any{
					"com.mumfrey:liteloader": map[string]any{
						"latest": map[string]any{
							"version":   "1.7.10-SNAPSHOT",
							"stream":    "snapshot",
							"md5":       "def",
							"timestamp": 1400000000,
							"libraries": []any{},
						},
					},
				},
			},
			"1.6.4": map[string]any{
				"artefacts": map[string]any{
					"com.mumfrey:liteloader": map[string]any{
						"latest": map[string]any{"version": "1.6.4-SNAPSHOT", "stream": "release"},
					},
				},
			},
		},
	})
}

func TestLiteLoaderVersions(t *testing.T) {
	fetcher := newFakeFetcher()
	fetcher.on(liteMirrorURL, liteVersionsJSON(t))
	fetcher.on(liteOfficialURL, liteVersionsJSON(t))
	registry := NewRegistry(fetcher, config.Launcher{})
	entries, err := registry.Versions(context.Background(), LiteLoader, "1.12.2")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %+v", entries)
	}
	e := entries[0]
	if e.Version != "1.12.2-SNAPSHOT" || e.ReleaseType != "stable" {
		t.Fatalf("entry = %+v", e)
	}
	if e.FileName != "liteloader-installer-1.12.2-00-SNAPSHOT.jar" {
		t.Fatalf("FileName = %q", e.FileName)
	}
	wantURL := "http://jenkins.liteloader.com/job/LiteLoaderInstaller%201.12.2/lastSuccessfulBuild/artifact/build/libs/liteloader-installer-1.12.2-00-SNAPSHOT.jar"
	if e.InstallerJarURL != wantURL {
		t.Fatalf("InstallerJarURL = %q, want %q", e.InstallerJarURL, wantURL)
	}
	if e.ReleaseTime != "2017-07-14T02:40:00Z" {
		t.Fatalf("ReleaseTime = %q", e.ReleaseTime)
	}
	calls := fetcher.Calls()
	if len(calls) == 0 || calls[0] != liteMirrorURL {
		t.Fatalf("默认应镜像优先: %v", calls)
	}

	legacy, err := registry.Versions(context.Background(), LiteLoader, "1.7.10")
	if err != nil {
		t.Fatal(err)
	}
	if len(legacy) != 1 || legacy[0].ReleaseType != "beta" {
		t.Fatalf("legacy = %+v", legacy)
	}
	if legacy[0].InstallerJarURL != "https://dl.liteloader.com/redist/1.7.10/liteloader-installer-1.7.10-04.jar" {
		t.Fatalf("legacy URL = %q", legacy[0].InstallerJarURL)
	}

	if _, err := registry.Versions(context.Background(), LiteLoader, "1.6.4"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("1.6.4 应被过滤, got %v", err)
	}
	if _, err := registry.Versions(context.Background(), LiteLoader, "1.13.2"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("1.13.2 应返回 ErrUnsupported, got %v", err)
	}
}

func TestLiteLoaderResolveManifest(t *testing.T) {
	fetcher := newFakeFetcher()
	fetcher.on(liteMirrorURL, liteVersionsJSON(t))
	registry := NewRegistry(fetcher, config.Launcher{})
	profile, err := registry.Resolve(context.Background(), Spec{Kind: LiteLoader, GameVersion: "1.12.2"}, ResolveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if profile.VersionID != "1.12.2-LiteLoader" || profile.LoaderVersion != "1.12.2-SNAPSHOT" {
		t.Fatalf("profile = %+v", profile)
	}
	if len(profile.Steps) != 0 || len(profile.Artifacts) != 0 {
		t.Fatalf("LiteLoader 应直出清单: %+v", profile)
	}
	var manifest struct {
		ID           string `json:"id"`
		InheritsFrom string `json:"inheritsFrom"`
		Jar          string `json:"jar"`
		MainClass    string `json:"mainClass"`
		Arguments    struct {
			Game []string `json:"game"`
		} `json:"arguments"`
		Libraries []struct {
			Name string `json:"name"`
		} `json:"libraries"`
	}
	if err := json.Unmarshal(profile.ManifestJSON, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.ID != "1.12.2-LiteLoader" || manifest.InheritsFrom != "1.12.2" || manifest.Jar != "1.12.2" {
		t.Fatalf("manifest = %+v", manifest)
	}
	if manifest.MainClass != "net.minecraft.launchwrapper.Launch" {
		t.Fatalf("mainClass = %q", manifest.MainClass)
	}
	if len(manifest.Arguments.Game) != 2 || manifest.Arguments.Game[0] != "--tweakClass" || manifest.Arguments.Game[1] != "com.mumfrey.liteloader.launch.LiteLoaderTweaker" {
		t.Fatalf("arguments = %+v", manifest.Arguments)
	}
	if len(manifest.Libraries) != 2 || manifest.Libraries[0].Name != "com.example:lib:1.0" || manifest.Libraries[1].Name != "com.mumfrey:liteloader:1.12.2-SNAPSHOT" {
		t.Fatalf("libraries = %+v", manifest.Libraries)
	}
	_, err = registry.Resolve(context.Background(), Spec{Kind: LiteLoader, GameVersion: "1.13.2"}, ResolveOptions{})
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("应返回 ErrUnsupported, got %v", err)
	}
	_, err = registry.Resolve(context.Background(), Spec{Kind: LiteLoader, GameVersion: "1.12.2", LoaderVersion: "9.9"}, ResolveOptions{})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("应返回 ErrNotFound, got %v", err)
	}
}
