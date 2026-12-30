package install

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryRollbackOnlyDeletesRegisteredPaths(t *testing.T) {
	dir := t.TempDir()
	keep := filepath.Join(dir, "keep.txt")
	created := filepath.Join(dir, "created.txt")
	if err := os.WriteFile(keep, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := Begin(dir, "1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	r.RegisterCreated(created)
	if err := os.WriteFile(created, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := r.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(created); !os.IsNotExist(err) {
		t.Fatal("登记路径应被删除")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("未登记文件应保留: %v", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("原本存在的目录应保留: %v", err)
	}
}

func TestRecoveryRestoresExistingCoreFiles(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "1.20.4.json")
	jarPath := filepath.Join(dir, "1.20.4.jar")
	if err := os.WriteFile(jsonPath, []byte("old-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jarPath, []byte("old-jar"), 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := Begin(dir, "1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jsonPath, []byte("new-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(jarPath); err != nil {
		t.Fatal(err)
	}
	r.RegisterCreated(jsonPath)
	r.RegisterCreated(jarPath)

	if err := r.Rollback(); err != nil {
		t.Fatal(err)
	}
	gotJSON, err := os.ReadFile(jsonPath)
	if err != nil || string(gotJSON) != "old-json" {
		t.Fatalf("json 未还原: %q, %v", gotJSON, err)
	}
	gotJar, err := os.ReadFile(jarPath)
	if err != nil || string(gotJar) != "old-jar" {
		t.Fatalf("jar 未还原: %q, %v", gotJar, err)
	}
	if _, err := os.Stat(filepath.Join(dir, BackupFolderName)); !os.IsNotExist(err) {
		t.Fatal("备份目录应被清理")
	}
}

func TestRecoveryCommitClearsBackups(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "1.20.4.json")
	if err := os.WriteFile(jsonPath, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := Begin(dir, "1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jsonPath, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, BackupFolderName)); !os.IsNotExist(err) {
		t.Fatal("提交后备份目录应清空")
	}
	got, err := os.ReadFile(jsonPath)
	if err != nil || string(got) != "new" {
		t.Fatalf("提交后应保留新文件: %q, %v", got, err)
	}
}

func TestRecoveryRemovesNewlyCreatedDirectory(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "versions", "1.20.4")

	r, err := Begin(dir, "1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "natives"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.RegisterCreated(dir)
	if err := r.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("安装前不存在的目录应被整体删除")
	}
}

func TestRecoveryIgnoresPathsOutsideInstance(t *testing.T) {
	dir := t.TempDir()
	shared := filepath.Join(t.TempDir(), "shared.jar")
	if err := os.WriteFile(shared, []byte("shared"), 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := Begin(dir, "1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	r.RegisterCreated(shared)
	if err := r.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(shared); err != nil {
		t.Fatalf("共享库不得被回滚: %v", err)
	}
}
