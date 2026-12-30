package loader

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/config"
)

const (
	optiOfficialURL = "https://optifine.net/downloads"
	optiMirrorURL   = "https://bmclapi2.bangbang93.com/optifine/versionList"
)

func optiRow(name, forge, date string) string {
	return `<tr><td class='colForge'>` + forge + `</td><td class='colDate'>` + date + `</td>` +
		`<td><a href="OptiFine_` + name + `.jar">Download</a></td></tr>`
}

func optiOfficialHTML(t *testing.T, game string) string {
	t.Helper()
	if game == "1.12.2" {
		return `<html>` + optiRow("1.12.2_HD_U_C8", "Forge N/A", "2.1.2024") + `</html>`
	}
	return `<html>` +
		optiRow("1.20.4_HD_U_I7", "NeoForge #119", "3.1.2024") +
		optiRow("1.20.4_HD_U_I6", "Forge 47.1.99", "2.1.2024") +
		optiRow("1.12.2_HD_U_C8", "Forge N/A", "1.1.2024") +
		`</html>`
}

func TestOptiFineOfficialHTMLVersions(t *testing.T) {
	fetcher := newFakeFetcher()
	fetcher.on(optiOfficialURL, optiOfficialHTML(t, "1.20.4"))
	registry := NewRegistry(fetcher, config.Launcher{PreferMojang: true})
	entries, err := registry.Versions(context.Background(), OptiFine, "1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	if entries[0].Version != "1.20.4-OptiFine_HD_U_I7" || entries[1].Version != "1.20.4-OptiFine_HD_U_I6" {
		t.Fatalf("应按版本倒序: %+v", entries)
	}
	neo := entries[0]
	if neo.RequiredForgeVersion != "" || neo.RequiredNeoForgeVersion != "119" {
		t.Fatalf("NeoForge 兼容字段错误: %+v", neo)
	}
	if neo.FileName != "OptiFine_1.20.4_HD_U_I7.jar" || neo.DisplayName != "1.20.4 I7" {
		t.Fatalf("文件名/显示名错误: %+v", neo)
	}
	if neo.ReleaseTime != "2024-01-03" || neo.ReleaseType != "stable" {
		t.Fatalf("时间/类型错误: %+v", neo)
	}
	if neo.URL != "https://bmclapi2.bangbang93.com/optifine/1.20.4/HD_U/I7" {
		t.Fatalf("URL = %q", neo.URL)
	}
	forge := entries[1]
	if forge.RequiredForgeVersion != "47.1.99" || forge.RequiredNeoForgeVersion != "" {
		t.Fatalf("Forge 兼容字段错误: %+v", forge)
	}
	if forge.URL != "https://bmclapi2.bangbang93.com/optifine/1.20.4/HD_U/I6" {
		t.Fatalf("URL = %q", forge.URL)
	}
}

func TestOptiFineBMCLAPIVersions(t *testing.T) {
	fetcher := newFakeFetcher()
	fetcher.on(optiMirrorURL, mustJSON(t, []map[string]string{
		{"mcversion": "1.13.2", "patch": "E7", "type": "HD_U", "filename": "OptiFine_1.13.2_HD_U_E7.jar", "forge": "Forge 47.1.99"},
		{"mcversion": "26.2", "patch": "pre5", "type": "HD_U_K2", "filename": "preview_OptiFine_26.2_HD_U_K2_pre5.jar", "forge": "Forge N/A"},
	}))
	registry := NewRegistry(fetcher, config.Launcher{})
	entries, err := registry.Versions(context.Background(), OptiFine, "1.13.2")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %+v", entries)
	}
	e := entries[0]
	if e.Version != "1.13.2-OptiFine_HD_U_E7" || e.DisplayName != "1.13.2 E7" {
		t.Fatalf("entry = %+v", e)
	}
	if e.URL != "https://bmclapi2.bangbang93.com/optifine/1.13.2/HD_U/E7" {
		t.Fatalf("URL = %q", e.URL)
	}
	if e.RequiredForgeVersion != "47.1.99" {
		t.Fatalf("compat = %+v", e)
	}
	previewEntries, err := registry.Versions(context.Background(), OptiFine, "26.2")
	if err != nil {
		t.Fatal(err)
	}
	if len(previewEntries) != 1 {
		t.Fatalf("preview entries = %+v", previewEntries)
	}
	p := previewEntries[0]
	if p.Version != "26.2-OptiFine_HD_U_K2_pre5" || p.ReleaseType != "beta" {
		t.Fatalf("preview = %+v", p)
	}
	if p.URL != "https://bmclapi2.bangbang93.com/optifine/26.2/HD_U_K2/pre5" {
		t.Fatalf("preview URL = %q", p.URL)
	}
	if p.RequiredForgeVersion != "" || p.RequiredNeoForgeVersion != "" {
		t.Fatalf("N/A 应清空兼容字段: %+v", p)
	}
}

func TestOptiFineResolveModernInstaller(t *testing.T) {
	fetcher := newFakeFetcher()
	fetcher.on(optiOfficialURL, optiOfficialHTML(t, "1.20.4"))
	fetcher.on("https://optifine.net/adloadx?f=OptiFine_1.20.4_HD_U_I7.jar", `<a href="downloadx?f=OptiFine_1.20.4_HD_U_I7.jar&x=abc">ok</a>`)
	registry := NewRegistry(fetcher, config.Launcher{PreferMojang: true})
	gameDir := t.TempDir()
	cacheDir := t.TempDir()
	profile, err := registry.Resolve(context.Background(), Spec{Kind: OptiFine, GameVersion: "1.20.4"}, ResolveOptions{GameDir: gameDir, CacheDir: cacheDir})
	if err != nil {
		t.Fatal(err)
	}
	if profile.VersionID != "1.20.4-OptiFine_HD_U_I7" || profile.LoaderVersion != "HD_U_I7" {
		t.Fatalf("profile = %+v", profile)
	}
	if len(profile.ManifestJSON) != 0 {
		t.Fatalf("安装器型不应有 ManifestJSON")
	}
	if len(profile.Artifacts) != 1 || len(profile.Steps) != 1 {
		t.Fatalf("profile = %+v", profile)
	}
	artifact := profile.Artifacts[0]
	if artifact.URL != "https://optifine.net/downloadx?f=OptiFine_1.20.4_HD_U_I7.jar&x=abc" {
		t.Fatalf("URL = %q", artifact.URL)
	}
	if len(artifact.Mirrors) != 1 || artifact.Mirrors[0] != "https://bmclapi2.bangbang93.com/optifine/1.20.4/HD_U/I7" {
		t.Fatalf("Mirrors = %v", artifact.Mirrors)
	}
	if artifact.Dest != filepath.Join(cacheDir, "installers", "OptiFine_1.20.4_HD_U_I7.jar") {
		t.Fatalf("Dest = %q", artifact.Dest)
	}
	step := profile.Steps[0]
	if len(step.Args) != 0 || step.WorkDir != gameDir {
		t.Fatalf("step = %+v", step)
	}
	if step.ExpectManifest != filepath.Join(gameDir, "versions", "1.20.4-OptiFine_HD_U_I7", "1.20.4-OptiFine_HD_U_I7.json") {
		t.Fatalf("ExpectManifest = %q", step.ExpectManifest)
	}
}

func TestOptiFineResolveLegacyManifest(t *testing.T) {
	fetcher := newFakeFetcher()
	fetcher.on(optiOfficialURL, optiOfficialHTML(t, "1.12.2"))
	registry := NewRegistry(fetcher, config.Launcher{PreferMojang: true})
	gameDir := t.TempDir()
	cacheDir := t.TempDir()
	profile, err := registry.Resolve(context.Background(), Spec{Kind: OptiFine, GameVersion: "1.12.2", LoaderVersion: "HD_U_C8"}, ResolveOptions{GameDir: gameDir, CacheDir: cacheDir})
	if err != nil {
		t.Fatal(err)
	}
	if profile.VersionID != "1.12.2-OptiFine_HD_U_C8" || profile.LoaderVersion != "HD_U_C8" {
		t.Fatalf("profile = %+v", profile)
	}
	if len(profile.Steps) != 0 || len(profile.Artifacts) != 1 {
		t.Fatalf("旧版应直出清单并只下载 jar: %+v", profile)
	}
	var manifest struct {
		ID              string `json:"id"`
		InheritsFrom    string `json:"inheritsFrom"`
		MainClass       string `json:"mainClass"`
		LegacyArguments string `json:"minecraftArguments"`
		Libraries       []struct {
			Name string `json:"name"`
		} `json:"libraries"`
	}
	if err := json.Unmarshal(profile.ManifestJSON, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.ID != "1.12.2-OptiFine_HD_U_C8" || manifest.InheritsFrom != "1.12.2" {
		t.Fatalf("manifest = %+v", manifest)
	}
	if manifest.MainClass != "net.minecraft.launchwrapper.Launch" {
		t.Fatalf("mainClass = %q", manifest.MainClass)
	}
	if !strings.Contains(manifest.LegacyArguments, "optifine.OptiFineTweaker") {
		t.Fatalf("minecraftArguments = %q", manifest.LegacyArguments)
	}
	if len(manifest.Libraries) != 2 || manifest.Libraries[0].Name != "optifine:OptiFine:1.12.2_HD_U_C8" {
		t.Fatalf("libraries = %+v", manifest.Libraries)
	}
	wantDest := filepath.Join(gameDir, "libraries", "optifine", "OptiFine", "1.12.2_HD_U_C8", "OptiFine-1.12.2_HD_U_C8.jar")
	if profile.Artifacts[0].Dest != wantDest {
		t.Fatalf("Dest = %q, want %q", profile.Artifacts[0].Dest, wantDest)
	}
}

func TestOptiFineResolveNotFound(t *testing.T) {
	fetcher := newFakeFetcher()
	fetcher.on(optiOfficialURL, optiOfficialHTML(t, "1.20.4"))
	registry := NewRegistry(fetcher, config.Launcher{PreferMojang: true})
	_, err := registry.Resolve(context.Background(), Spec{Kind: OptiFine, GameVersion: "1.20.4", LoaderVersion: "9.9"}, ResolveOptions{GameDir: t.TempDir(), CacheDir: t.TempDir()})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("应返回 ErrNotFound, got %v", err)
	}
}
