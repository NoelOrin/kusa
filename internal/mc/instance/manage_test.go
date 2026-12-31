package instance

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCopyDuplicatesInstanceAndMetadata(t *testing.T) {
	m := newManager(t)
	if _, err := m.Create(context.Background(), Instance{Name: "src", VersionID: "1.20.4", Isolated: true, MemoryMB: 4096}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(m.VersionsRoot(), "src")
	modPath := filepath.Join(dir, "mods", "a.jar")
	if err := os.WriteFile(modPath, []byte("mod"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := m.Copy(context.Background(), "src", "dst")
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if got.Name != "dst" || got.VersionID != "dst" || got.MemoryMB != 4096 {
		t.Fatalf("复制结果 = %+v", got)
	}
	if _, err := os.Stat(filepath.Join(m.VersionsRoot(), "dst", "mods", "a.jar")); err != nil {
		t.Fatalf("文件未复制: %v", err)
	}
	meta, err := m.Get(context.Background(), "dst")
	if err != nil || meta.Name != "dst" {
		t.Fatalf("元数据 = %+v, %v", meta, err)
	}
	if _, err := m.Copy(context.Background(), "src", "dst"); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("目标已存在应返回 ErrDuplicate，得到 %v", err)
	}
	if _, err := m.Copy(context.Background(), "src", "src"); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("复制到自身应返回 ErrDuplicate，得到 %v", err)
	}
	if _, err := m.Copy(context.Background(), "src", "bad/name"); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("非法目标名应返回 ErrInvalidName，得到 %v", err)
	}
	if _, err := m.Copy(context.Background(), "missing", "dst2"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("来源不存在应返回 ErrNotFound，得到 %v", err)
	}
	if _, err := os.Stat(filepath.Join(m.VersionsRoot(), "dst2")); !os.IsNotExist(err) {
		t.Fatal("失败时不应留下目标目录")
	}
}

func TestCopyRejectsSymlinks(t *testing.T) {
	m := newManager(t)
	if _, err := m.Create(context.Background(), Instance{Name: "src", VersionID: "1.20.4", Isolated: true}); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(m.VersionsRoot(), "src", "link.txt")); err != nil {
		t.Skipf("当前环境不支持符号链接: %v", err)
	}
	if _, err := m.Copy(context.Background(), "src", "dst"); err == nil {
		t.Fatal("含符号链接的实例应拒绝复制")
	}
	if _, err := os.Stat(filepath.Join(m.VersionsRoot(), "dst")); !os.IsNotExist(err) {
		t.Fatal("复制失败不应留下目标目录")
	}
}

func TestImportArchiveRoundTrip(t *testing.T) {
	m := newManager(t)
	if _, err := m.Create(context.Background(), Instance{Name: "pack", VersionID: "1.20.4", Isolated: true, MemoryMB: 2048}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(m.VersionsRoot(), "pack")
	for _, rel := range []string{"mods/a.jar", "config/options.txt", "saves/World/level.dat"} {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(rel), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dest := filepath.Join(t.TempDir(), "pack.zip")
	opts := ExportOptions{IncludeMods: true, IncludeSaves: true, IncludeConfigs: true}
	if err := m.Export(context.Background(), "pack", dest, opts, nil); err != nil {
		t.Fatal(err)
	}
	if err := m.Delete(context.Background(), "pack"); err != nil {
		t.Fatal(err)
	}
	got, err := m.ImportArchive(context.Background(), dest)
	if err != nil {
		t.Fatalf("ImportArchive: %v", err)
	}
	if got.Name != "pack" || got.VersionID != "pack" || got.MemoryMB != 2048 {
		t.Fatalf("导入结果 = %+v", got)
	}
	for _, rel := range []string{"instance.json", "mods/a.jar", "config/options.txt", "saves/World/level.dat"} {
		if _, err := os.Stat(filepath.Join(m.VersionsRoot(), "pack", rel)); err != nil {
			t.Fatalf("导入缺少 %s: %v", rel, err)
		}
	}
	if _, err := m.ImportArchive(context.Background(), dest); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("重复导入应返回 ErrDuplicate，得到 %v", err)
	}
}

func writeZipFile(t *testing.T, path string, entries map[string][]byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestImportArchiveSupportsWrappedRootAndDerivesMissingName(t *testing.T) {
	m := newManager(t)
	meta, err := json.Marshal(Instance{Name: "wrapped", VersionID: "1.21.1"})
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "whatever.zip")
	writeZipFile(t, dest, map[string][]byte{
		"outer/instance.json": meta,
		"outer/mods/b.jar":    []byte("mod"),
	})
	got, err := m.ImportArchive(context.Background(), dest)
	if err != nil {
		t.Fatalf("ImportArchive: %v", err)
	}
	if got.Name != "wrapped" || got.VersionID != "wrapped" {
		t.Fatalf("导入结果 = %+v", got)
	}
	if _, err := os.Stat(filepath.Join(m.VersionsRoot(), "wrapped", "mods", "b.jar")); err != nil {
		t.Fatalf("嵌套目录内文件未导入: %v", err)
	}

	meta2, err := json.Marshal(Instance{VersionID: "1.21.1"})
	if err != nil {
		t.Fatal(err)
	}
	dest2 := filepath.Join(t.TempDir(), "fromfile.zip")
	writeZipFile(t, dest2, map[string][]byte{"instance.json": meta2})
	got2, err := m.ImportArchive(context.Background(), dest2)
	if err != nil {
		t.Fatalf("ImportArchive 无名称: %v", err)
	}
	if got2.Name != "fromfile" {
		t.Fatalf("缺失实例名应回落到压缩包名，得到 %q", got2.Name)
	}
}

func TestImportArchiveRejectsTraversalAndInvalidArchive(t *testing.T) {
	m := newManager(t)
	dest := filepath.Join(t.TempDir(), "evil.zip")
	writeZipFile(t, dest, map[string][]byte{
		"../evil.txt": []byte("x"),
	})
	if _, err := m.ImportArchive(context.Background(), dest); err == nil {
		t.Fatal("越界条目应被拒绝")
	}
	if _, err := os.Stat(filepath.Join(m.VersionsRoot(), "..", "evil.txt")); !os.IsNotExist(err) {
		t.Fatal("越界条目不应写到实例根目录之外")
	}

	noMeta := filepath.Join(t.TempDir(), "nometa.zip")
	writeZipFile(t, noMeta, map[string][]byte{"readme.txt": []byte("x")})
	if _, err := m.ImportArchive(context.Background(), noMeta); !errors.Is(err, ErrCorruptMetadata) {
		t.Fatalf("缺少 instance.json 应返回 ErrCorruptMetadata，得到 %v", err)
	}
	if _, err := m.ImportArchive(context.Background(), filepath.Join(t.TempDir(), "missing.zip")); err == nil {
		t.Fatal("不存在的压缩包应报错")
	}
}
