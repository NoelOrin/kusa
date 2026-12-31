package saves

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/NoelOrin/kusa/internal/nbt"
)

func writeTestSave(t *testing.T, savesDir, id, levelName string) {
	t.Helper()
	dir := filepath.Join(savesDir, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := nbt.WriteGzip(filepath.Join(dir, "level.dat"), map[string]any{
		"Data": map[string]any{"LevelName": levelName, "DataVersion": int32(3700)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "region.mca"), []byte("region"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRenameSaveUpdatesLevelName(t *testing.T) {
	dir := t.TempDir()
	writeTestSave(t, dir, "old", "旧世界")
	if err := Rename(context.Background(), dir, "old", "new"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "old")); !os.IsNotExist(err) {
		t.Fatal("旧目录应已改名")
	}
	root, err := nbt.ReadGzip(filepath.Join(dir, "new", "level.dat"))
	if err != nil {
		t.Fatalf("读取改名后的 level.dat: %v", err)
	}
	level, err := ParseLevel(root)
	if err != nil || level.Name != "new" {
		t.Fatalf("LevelName = %q err=%v, want new", level.Name, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "new", "region.mca")); err != nil {
		t.Fatalf("存档内容应保留: %v", err)
	}
}

func TestRenameSaveRejectsExistingTarget(t *testing.T) {
	dir := t.TempDir()
	writeTestSave(t, dir, "a", "A")
	writeTestSave(t, dir, "b", "B")
	if err := Rename(context.Background(), dir, "a", "b"); !errors.Is(err, ErrExists) {
		t.Fatalf("重名应返回 ErrExists, got %v", err)
	}
}

func TestCopySaveClonesDirectoryAndLevelName(t *testing.T) {
	dir := t.TempDir()
	writeTestSave(t, dir, "src", "源")
	if err := Copy(context.Background(), dir, "src", "dst"); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	root, err := nbt.ReadGzip(filepath.Join(dir, "dst", "level.dat"))
	if err != nil {
		t.Fatal(err)
	}
	if level, _ := ParseLevel(root); level.Name != "dst" {
		t.Fatalf("副本 LevelName = %q, want dst", level.Name)
	}
	if _, err := os.Stat(filepath.Join(dir, "src", "region.mca")); err != nil {
		t.Fatalf("源存档应保留: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "dst", "region.mca")); err != nil {
		t.Fatalf("副本应包含存档内容: %v", err)
	}
}

func TestDatapackLifecycle(t *testing.T) {
	dir := t.TempDir()
	writeTestSave(t, dir, "world", "世界")
	ctx := context.Background()

	if items, err := ListDatapacks(ctx, dir, "world"); err != nil || len(items) != 0 {
		t.Fatalf("初始数据包 = %v err=%v", items, err)
	}
	zipPath := filepath.Join(t.TempDir(), "pack.zip")
	if err := os.WriteFile(zipPath, []byte("PK"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ImportDatapack(ctx, dir, "world", zipPath); err != nil {
		t.Fatalf("ImportDatapack: %v", err)
	}
	if err := ImportDatapack(ctx, dir, "world", zipPath); !errors.Is(err, ErrExists) {
		t.Fatalf("重复导入应返回 ErrExists, got %v", err)
	}
	items, err := ListDatapacks(ctx, dir, "world")
	if err != nil || len(items) != 1 || items[0].Name != "pack.zip" {
		t.Fatalf("导入后数据包 = %+v err=%v", items, err)
	}

	// 目录形态的数据包
	packDir := filepath.Join(t.TempDir(), "dirpack")
	if err := os.MkdirAll(packDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "pack.mcmeta"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ImportDatapack(ctx, dir, "world", packDir); err != nil {
		t.Fatalf("ImportDatapack(dir): %v", err)
	}
	if items, _ := ListDatapacks(ctx, dir, "world"); len(items) != 2 {
		t.Fatalf("目录数据包未导入: %+v", items)
	}

	if err := DeleteDatapack(dir, "world", "pack.zip"); err != nil {
		t.Fatalf("DeleteDatapack: %v", err)
	}
	if items, _ := ListDatapacks(ctx, dir, "world"); len(items) != 1 || items[0].Name != "dirpack" {
		t.Fatalf("删除后数据包 = %+v", items)
	}
	if err := DeleteDatapack(dir, "world", "../escape"); err == nil {
		t.Fatal("非法名称应被拒绝")
	}
}
