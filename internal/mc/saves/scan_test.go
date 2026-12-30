package saves

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestScanValidAndCorruptCoexist(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"Alpha", "Beta"} {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		makeLevelFile(t, dir, name)
	}
	broken := filepath.Join(root, "Broken")
	if err := os.MkdirAll(broken, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, "level.dat"), []byte("not gzip"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Scan(context.Background(), root)
	if !errors.Is(err, ErrCorruptNBT) {
		t.Fatalf("损坏存档应通过 ScanError 报告 ErrCorruptNBT，得到 %v", err)
	}
	var se *ScanError
	if !errors.As(err, &se) || se.Path != broken {
		t.Fatalf("ScanError 应指向 %s，得到 %+v", broken, se)
	}
	if len(got) != 2 || got[0].Name != "Alpha" || got[1].Name != "Beta" {
		t.Fatalf("有效存档应完整返回: %+v", got)
	}
}

func TestScanMissingRoot(t *testing.T) {
	got, err := Scan(context.Background(), filepath.Join(t.TempDir(), "nope"))
	if err != nil {
		t.Fatalf("目录不存在应返回空列表与 nil: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("应为空: %+v", got)
	}
}

func TestScanSkipsNonSaveDir(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{".hidden", "not-a-save", "plain.txt"} {
		path := filepath.Join(root, name)
		if name == "plain.txt" {
			if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Scan(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("无 level.dat 的目录应跳过: %+v", got)
	}
}

func TestScanContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	root := t.TempDir()
	dir := filepath.Join(root, "World")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	makeLevelFile(t, dir, "World")

	if _, err := Scan(ctx, root); !errors.Is(err, context.Canceled) {
		t.Fatalf("取消的 ctx 应中止扫描，得到 %v", err)
	}
}

func TestLoadReportsMissingLevelDat(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Empty")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(context.Background(), dir); !errors.Is(err, ErrLevelDatMissing) {
		t.Fatalf("err = %v, want ErrLevelDatMissing", err)
	}
}

func TestScanRealMinecraftSaves(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("无法获取用户目录")
	}
	var dir string
	if runtime.GOOS == "darwin" {
		dir = filepath.Join(home, "Library", "Application Support", "minecraft", "saves")
	} else {
		dir = filepath.Join(home, "AppData", "Roaming", ".minecraft", "saves")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Skip("本机无 Minecraft 存档数据")
	}
	if _, err := Scan(context.Background(), dir); err != nil {
		t.Logf("真实存档扫描有部分损坏: %v", err)
	}
}
