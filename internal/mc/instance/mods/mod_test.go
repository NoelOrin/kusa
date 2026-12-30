package mods

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func jarBytes(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func writeJar(t *testing.T, path string, files map[string][]byte) {
	t.Helper()
	if err := os.WriteFile(path, jarBytes(t, files), 0o644); err != nil {
		t.Fatal(err)
	}
}

func hasDep(deps []ModDependency, modID string) (ModDependency, bool) {
	for _, d := range deps {
		if d.ModID == modID {
			return d, true
		}
	}
	return ModDependency{}, false
}

func TestParseFabricModJSONWithJarInJar(t *testing.T) {
	dir := t.TempDir()
	nested := jarBytes(t, map[string][]byte{
		"fabric.mod.json": []byte(`{"schemaVersion":1,"id":"nested","version":"0.1.0","depends":{"nestedlib":">=1.0"}}`),
	})
	path := filepath.Join(dir, "example.jar")
	writeJar(t, path, map[string][]byte{
		"fabric.mod.json": []byte(`{
			"schemaVersion": 1,
			"id": "example",
			"name": "Example Mod",
			"version": "1.2.3",
			"depends": {"fabricloader": ">=0.14.0", "minecraft": "~1.20.1"},
			"recommends": {"sodium": "*"}
		}`),
		"META-INF/jars/nested.jar": nested,
	})

	info, err := ParseJar(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if info.ModID != "example" || info.Name != "Example Mod" || info.Version != "1.2.3" {
		t.Fatalf("字段错误: %+v", info)
	}
	if info.Loader != ModLoaderFabric || info.MCVersion != "~1.20.1" {
		t.Fatalf("loader/mcversion 错误: %+v", info)
	}
	if info.Disabled || info.FileName != "example.jar" || len(info.SHA256) != 64 {
		t.Fatalf("文件属性错误: %+v", info)
	}
	if d, ok := hasDep(info.Dependencies, "fabricloader"); !ok || !d.Required {
		t.Fatalf("缺少必需依赖 fabricloader: %+v", info.Dependencies)
	}
	if d, ok := hasDep(info.Dependencies, "sodium"); !ok || d.Required {
		t.Fatalf("recommends 应为可选依赖: %+v", info.Dependencies)
	}
	if d, ok := hasDep(info.Dependencies, "nestedlib"); !ok || !d.Required {
		t.Fatalf("jar-in-jar 依赖未合并: %+v", info.Dependencies)
	}
}

func TestParseForgeMCModInfo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.jar")
	writeJar(t, path, map[string][]byte{
		"mcmod.info": []byte(`[{"modid":"legacy","name":"Legacy Mod","version":"2.0","mcversion":"1.12.2","dependencies":["required-after:forge@[14.23,)","after:baubles","optional:jei"]}]`),
	})
	info, err := ParseJar(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if info.ModID != "legacy" || info.Name != "Legacy Mod" || info.Loader != ModLoaderForge || info.MCVersion != "1.12.2" {
		t.Fatalf("字段错误: %+v", info)
	}
	if d, ok := hasDep(info.Dependencies, "forge"); !ok || !d.Required || d.VersionRange != "[14.23,)" {
		t.Fatalf("forge 依赖解析错误: %+v", info.Dependencies)
	}
	if d, ok := hasDep(info.Dependencies, "baubles"); !ok || d.Required {
		t.Fatalf("after 依赖应为可选: %+v", info.Dependencies)
	}
	if d, ok := hasDep(info.Dependencies, "jei"); !ok || d.Required {
		t.Fatalf("optional 依赖应为可选: %+v", info.Dependencies)
	}
}

func TestParseNeoForgeModsToml(t *testing.T) {
	path := filepath.Join(t.TempDir(), "neo.jar")
	writeJar(t, path, map[string][]byte{
		"META-INF/mods.toml": []byte("modLoader=\"javafml\"\nloaderVersion=\"[1,)\"\n[[mods]]\nmodId=\"example\"\nversion=\"1.0.0\"\ndisplayName=\"Example\"\n[[dependencies.example]]\nmodId=\"neoforge\"\nmandatory=true\nversionRange=\"[20.4,)\"\nside=\"BOTH\"\n[[dependencies.example]]\nmodId=\"minecraft\"\nmandatory=true\nversionRange=\"[1.20.4,1.21)\"\nside=\"CLIENT\"\n"),
	})
	info, err := ParseJar(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if info.ModID != "example" || info.Name != "Example" || info.Loader != ModLoaderNeoForge {
		t.Fatalf("字段错误: %+v", info)
	}
	if info.MCVersion != "[1.20.4,1.21)" {
		t.Fatalf("MCVersion = %q", info.MCVersion)
	}
	if d, ok := hasDep(info.Dependencies, "neoforge"); !ok || !d.Required || d.Side != "BOTH" {
		t.Fatalf("neoforge 依赖错误: %+v", info.Dependencies)
	}
	if d, ok := hasDep(info.Dependencies, "minecraft"); !ok || d.Side != "CLIENT" {
		t.Fatalf("minecraft 依赖错误: %+v", info.Dependencies)
	}
}

func TestParseNonModReturnsErrNotAMod(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plain.jar")
	writeJar(t, path, map[string][]byte{"readme.txt": []byte("not a mod")})
	if _, err := ParseJar(context.Background(), path); !errors.Is(err, ErrNotAMod) {
		t.Fatalf("err = %v, want ErrNotAMod", err)
	}
}

func TestScanDirReportsPerFileErrors(t *testing.T) {
	dir := t.TempDir()
	writeJar(t, filepath.Join(dir, "good.jar"), map[string][]byte{
		"fabric.mod.json": []byte(`{"id":"good","version":"1"}`),
	})
	writeJar(t, filepath.Join(dir, "off.jar.disabled"), map[string][]byte{
		"fabric.mod.json": []byte(`{"id":"off","version":"1"}`),
	})
	writeJar(t, filepath.Join(dir, "bad.jar"), map[string][]byte{"x.txt": []byte("x")})
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("ignore"), 0o644); err != nil {
		t.Fatal(err)
	}

	mods, errs, err := ScanDir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 2 {
		t.Fatalf("mods = %d, want 2: %+v", len(mods), mods)
	}
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "bad.jar") {
		t.Fatalf("逐文件错误 = %v", errs)
	}
	if mods[0].FileName != "good.jar" || mods[0].Disabled {
		t.Fatalf("good.jar 状态错误: %+v", mods[0])
	}
	if mods[1].FileName != "off.jar.disabled" || !mods[1].Disabled {
		t.Fatalf("off.jar.disabled 状态错误: %+v", mods[1])
	}
}

func TestSetEnabledTogglesSuffix(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "m.jar")
	writeJar(t, path, map[string][]byte{"fabric.mod.json": []byte(`{"id":"m","version":"1"}`)})

	disabledPath, err := SetEnabled(context.Background(), path, false)
	if err != nil {
		t.Fatal(err)
	}
	if disabledPath != path+".disabled" {
		t.Fatalf("disabledPath = %q", disabledPath)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("原文件应已改名")
	}
	if _, err := os.Stat(disabledPath); err != nil {
		t.Fatal(err)
	}

	enabledPath, err := SetEnabled(context.Background(), disabledPath, true)
	if err != nil {
		t.Fatal(err)
	}
	if enabledPath != path {
		t.Fatalf("enabledPath = %q", enabledPath)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestSetEnabledRejectsSuffixConflict(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "m.jar")
	writeJar(t, path, map[string][]byte{"fabric.mod.json": []byte(`{"id":"m","version":"1"}`)})
	writeJar(t, path+".disabled", map[string][]byte{"fabric.mod.json": []byte(`{"id":"m2","version":"1"}`)})
	if _, err := SetEnabled(context.Background(), path, false); err == nil {
		t.Fatal("目标后缀文件已存在应报错")
	}
}
