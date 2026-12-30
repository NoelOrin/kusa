package saves

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func makeZip(t *testing.T, path string, entries map[string][]byte) {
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

func makeLevelBytes(t *testing.T, name string) []byte {
	t.Helper()
	dir := t.TempDir()
	makeLevelFile(t, dir, name)
	data, err := os.ReadFile(filepath.Join(dir, "level.dat"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestImportDirectory(t *testing.T) {
	src := filepath.Join(t.TempDir(), "Imported")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	makeLevelFile(t, src, "Imported")
	if err := os.WriteFile(filepath.Join(src, "playerdata.txt"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	savesDir := filepath.Join(t.TempDir(), "saves")
	if err := os.MkdirAll(savesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Import(context.Background(), src, savesDir)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "Imported" || got.Name != "Imported" {
		t.Fatalf("导入结果 = %+v", got)
	}
	if _, err := os.Stat(filepath.Join(savesDir, "Imported", "playerdata.txt")); err != nil {
		t.Fatalf("附属文件未导入: %v", err)
	}
}

func TestImportZipWithLevelDat(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "backup.zip")
	makeZip(t, zipPath, map[string][]byte{
		"ZipWorld/level.dat": makeLevelBytes(t, "ZipWorld"),
		"ZipWorld/notes.txt": []byte("hi"),
	})

	savesDir := filepath.Join(t.TempDir(), "saves")
	if err := os.MkdirAll(savesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Import(context.Background(), zipPath, savesDir)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "ZipWorld" || got.Name != "ZipWorld" {
		t.Fatalf("导入结果 = %+v", got)
	}
	if _, err := os.Stat(filepath.Join(savesDir, "ZipWorld", "notes.txt")); err != nil {
		t.Fatalf("zip 附属文件未导入: %v", err)
	}
}

func TestImportZipRejectsPathTraversal(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "evil.zip")
	makeZip(t, zipPath, map[string][]byte{
		"../escape.txt":  []byte("bad"),
		"Good/level.dat": makeLevelBytes(t, "Good"),
	})

	savesDir := filepath.Join(t.TempDir(), "saves")
	if err := os.MkdirAll(savesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(context.Background(), zipPath, savesDir); err == nil {
		t.Fatal("路径穿越的 zip 应被拒绝")
	}
}

func TestImportDuplicateTarget(t *testing.T) {
	src := filepath.Join(t.TempDir(), "Dup")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	makeLevelFile(t, src, "Dup")

	savesDir := t.TempDir()
	if _, err := Import(context.Background(), src, savesDir); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(context.Background(), src, savesDir); !errors.Is(err, os.ErrExist) {
		t.Fatalf("重复导入应返回 os.ErrExist，得到 %v", err)
	}
}

func TestImportMissingLevelDat(t *testing.T) {
	src := filepath.Join(t.TempDir(), "NoLevel")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	savesDir := t.TempDir()
	if _, err := Import(context.Background(), src, savesDir); !errors.Is(err, ErrLevelDatMissing) {
		t.Fatalf("err = %v, want ErrLevelDatMissing", err)
	}
}
