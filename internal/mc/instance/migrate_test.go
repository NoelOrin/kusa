package instance

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateDataMovesGameDirsBetweenLayouts(t *testing.T) {
	root := t.TempDir()
	isolatedDir := filepath.Join(root, "versions", "demo")
	fileA := filepath.Join(isolatedDir, "mods", "a.jar")
	fileB := filepath.Join(isolatedDir, "saves", "World", "level.dat")
	for _, path := range []string{fileA, fileB} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	from := LayoutFor(root, isolatedDir, true)
	to := LayoutFor(root, isolatedDir, false)
	undo, err := MigrateData(from, to)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "mods", "a.jar")); err != nil {
		t.Fatalf("mods 未迁移到共享目录: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "saves", "World", "level.dat")); err != nil {
		t.Fatalf("saves 未迁移到共享目录: %v", err)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(fileA); err != nil {
		t.Fatalf("mods 未迁回隔离目录: %v", err)
	}
}

func TestMigrateDataRollsBackOnConflict(t *testing.T) {
	root := t.TempDir()
	isolatedDir := filepath.Join(root, "versions", "demo")
	from := LayoutFor(root, isolatedDir, true)
	to := LayoutFor(root, isolatedDir, false)
	srcA := filepath.Join(isolatedDir, "mods", "a.jar")
	srcB := filepath.Join(isolatedDir, "saves", "World")
	if err := os.MkdirAll(filepath.Dir(srcA), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcA, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(srcB, 0o755); err != nil {
		t.Fatal(err)
	}
	conflict := filepath.Join(root, "saves", "World")
	if err := os.MkdirAll(conflict, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateData(from, to); err == nil {
		t.Fatal("目标已存在时应报冲突")
	}
	if _, err := os.Stat(srcA); err != nil {
		t.Fatalf("冲突后未回滚已迁移的 mods: %v", err)
	}
	if _, err := os.Stat(srcB); err != nil {
		t.Fatalf("冲突后未保留 saves: %v", err)
	}
}

func TestMigrateDataUndoOnlyRevertsOwnEntries(t *testing.T) {
	root := t.TempDir()
	isolatedDir := filepath.Join(root, "versions", "demo")
	from := LayoutFor(root, isolatedDir, true)
	to := LayoutFor(root, isolatedDir, false)
	if err := os.MkdirAll(filepath.Join(isolatedDir, "mods"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(isolatedDir, "mods", "a.jar"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 共享目录已有其他实例的 mod：undo 不应把它带回隔离目录。
	if err := os.MkdirAll(filepath.Join(root, "mods"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "mods", "shared.jar"), []byte("s"), 0o644); err != nil {
		t.Fatal(err)
	}
	undo, err := MigrateData(from, to)
	if err != nil {
		t.Fatal(err)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(isolatedDir, "mods", "a.jar")); err != nil {
		t.Fatalf("undo 未还原本次条目: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "mods", "shared.jar")); err != nil {
		t.Fatalf("undo 不应移走既有共享条目: %v", err)
	}
	if _, err := os.Stat(filepath.Join(isolatedDir, "mods", "shared.jar")); !os.IsNotExist(err) {
		t.Fatal("既有共享条目被错误带回隔离目录")
	}
}
