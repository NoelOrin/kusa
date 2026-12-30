package saves

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestExportAndImportRoundTrip(t *testing.T) {
	root := t.TempDir()
	savesDir := filepath.Join(root, "saves")
	saveDir := filepath.Join(savesDir, "World")
	if err := os.MkdirAll(saveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	makeLevelFile(t, saveDir, "World")
	if err := os.WriteFile(filepath.Join(saveDir, "extra.txt"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "backup.zip")
	if err := Export(context.Background(), savesDir, "World", dest); err != nil {
		t.Fatalf("Export: %v", err)
	}
	if _, err := os.Stat(dest + ".part"); !os.IsNotExist(err) {
		t.Fatal("不应残留 .part 文件")
	}
	zr, err := zip.OpenReader(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["World/level.dat"] || !names["World/extra.txt"] {
		t.Fatalf("zip 条目 = %v", names)
	}

	restoreDir := filepath.Join(root, "restore")
	backup, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	backupPath := filepath.Join(root, "backup-copy.zip")
	if err := os.WriteFile(backupPath, backup, 0o644); err != nil {
		t.Fatal(err)
	}
	save, err := Import(context.Background(), backupPath, restoreDir)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if save.ID != "World" || save.Dir != filepath.Join(restoreDir, "World") {
		t.Fatalf("恢复结果 = %+v", save)
	}
	if _, err := os.Stat(filepath.Join(restoreDir, "World", "extra.txt")); err != nil {
		t.Fatalf("附属文件未恢复: %v", err)
	}
}

func TestExportRejectsUnsafePath(t *testing.T) {
	root := t.TempDir()
	savesDir := filepath.Join(root, "saves")
	saveDir := filepath.Join(savesDir, "World")
	if err := os.MkdirAll(saveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	makeLevelFile(t, saveDir, "World")

	if err := Export(context.Background(), savesDir, "../escape", filepath.Join(root, "a.zip")); err == nil {
		t.Fatal("非法存档 id 应被拒绝")
	}
	if err := Export(context.Background(), savesDir, "World", filepath.Join(saveDir, "inside.zip")); err == nil {
		t.Fatal("导出到存档目录内部应被拒绝")
	}
	if err := Export(context.Background(), savesDir, "Missing", filepath.Join(root, "b.zip")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("缺失存档应返回 ErrNotFound，得到 %v", err)
	}
	noLevel := filepath.Join(savesDir, "NoLevel")
	if err := os.MkdirAll(noLevel, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Export(context.Background(), savesDir, "NoLevel", filepath.Join(root, "c.zip")); !errors.Is(err, ErrLevelDatMissing) {
		t.Fatalf("缺 level.dat 应返回 ErrLevelDatMissing，得到 %v", err)
	}
}

func TestDeleteSaveAndValidateID(t *testing.T) {
	root := t.TempDir()
	savesDir := filepath.Join(root, "saves")
	saveDir := filepath.Join(savesDir, "World")
	if err := os.MkdirAll(saveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	makeLevelFile(t, saveDir, "World")
	other := filepath.Join(root, "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal(err)
	}

	if err := Delete(context.Background(), savesDir, "../other"); err == nil {
		t.Fatal("越界 id 应被拒绝")
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("越界删除不应影响其他目录: %v", err)
	}
	if err := Delete(context.Background(), savesDir, ""); err == nil {
		t.Fatal("空 id 应被拒绝")
	}
	if err := Delete(context.Background(), savesDir, "World"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(saveDir); !os.IsNotExist(err) {
		t.Fatal("存档目录未删除")
	}
	if err := Delete(context.Background(), savesDir, "World"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("重复删除应返回 ErrNotFound，得到 %v", err)
	}
}
