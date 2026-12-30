package mods

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestImportCopiesModAndRejectsDuplicates(t *testing.T) {
	dir := t.TempDir()
	modsDir := filepath.Join(dir, "mods")
	src := filepath.Join(dir, "example.jar")
	writeJar(t, src, map[string][]byte{
		"fabric.mod.json": []byte(`{"schemaVersion":1,"id":"example","name":"Example","version":"1.0.0"}`),
	})

	info, err := Import(context.Background(), src, modsDir)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if info.FileName != "example.jar" || info.ModID != "example" || info.Disabled {
		t.Fatalf("Import 结果 = %+v", info)
	}
	if _, err := os.Stat(filepath.Join(modsDir, "example.jar")); err != nil {
		t.Fatalf("mod 未复制到目录: %v", err)
	}
	if matches, _ := filepath.Glob(filepath.Join(modsDir, ".*.part")); len(matches) != 0 {
		t.Fatalf("残留临时文件: %v", matches)
	}

	if _, err := Import(context.Background(), src, modsDir); !errors.Is(err, os.ErrExist) {
		t.Fatalf("重复导入应返回 os.ErrExist，得到 %v", err)
	}
}

func TestImportRejectsInvalidSources(t *testing.T) {
	dir := t.TempDir()
	modsDir := filepath.Join(dir, "mods")

	if _, err := Import(context.Background(), filepath.Join(dir, "missing.jar"), modsDir); err == nil {
		t.Fatal("缺失来源应报错")
	}
	txt := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(txt, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(context.Background(), txt, modsDir); !errors.Is(err, ErrNotAMod) {
		t.Fatalf("非 jar 应返回 ErrNotAMod，得到 %v", err)
	}
	notMod := filepath.Join(dir, "plain.jar")
	if err := os.WriteFile(notMod, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(context.Background(), notMod, modsDir); err == nil {
		t.Fatal("无元数据的 jar 应报错")
	}
	if _, err := os.Stat(filepath.Join(modsDir, "plain.jar")); !os.IsNotExist(err) {
		t.Fatal("校验失败的文件不应落盘")
	}
}

func TestDeleteRemovesModAndValidatesName(t *testing.T) {
	dir := t.TempDir()
	modsDir := filepath.Join(dir, "mods")
	src := filepath.Join(dir, "example.jar")
	writeJar(t, src, map[string][]byte{
		"fabric.mod.json": []byte(`{"schemaVersion":1,"id":"example","version":"1.0.0"}`),
	})
	if _, err := Import(context.Background(), src, modsDir); err != nil {
		t.Fatal(err)
	}
	if _, err := Path(modsDir, "../escape.jar"); err == nil {
		t.Fatal("路径分隔符应被拒绝")
	}
	if _, err := Path(modsDir, "readme.txt"); !errors.Is(err, ErrNotAMod) {
		t.Fatalf("非 mod 后缀应返回 ErrNotAMod，得到 %v", err)
	}
	if err := Delete(context.Background(), modsDir, "example.jar"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(modsDir, "example.jar")); !os.IsNotExist(err) {
		t.Fatal("mod 文件未删除")
	}
	if err := Delete(context.Background(), modsDir, "example.jar"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("重复删除应返回 os.ErrNotExist，得到 %v", err)
	}
	if err := Delete(context.Background(), modsDir, "../data.jar"); err == nil {
		t.Fatal("越界路径应被拒绝")
	}
}
