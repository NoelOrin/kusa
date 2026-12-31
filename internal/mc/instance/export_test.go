package instance

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestExportZipContentsByOptions(t *testing.T) {
	m := newManager(t)
	if _, err := m.Create(context.Background(), Instance{Name: "exp", VersionID: "1.20.4", Isolated: true}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(m.VersionsRoot(), "exp")
	for _, rel := range []string{
		"saves/World/level.dat",
		"mods/example.jar",
		"config/options.txt",
		"options.txt",
	} {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(rel), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	dest := filepath.Join(t.TempDir(), "out.zip")
	err := m.Export(context.Background(), "exp", dest, ExportOptions{IncludeSaves: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dest + ".part"); !os.IsNotExist(err) {
		t.Fatal("不应残留 .part 文件")
	}
	names := zipNames(t, dest)
	assertContains(t, names, "instance.json", "saves/World/level.dat", "options.txt")
	assertNotContains(t, names, "mods/example.jar", "config/options.txt")
}

func TestExportProgressSerialized(t *testing.T) {
	m := newManager(t)
	if _, err := m.Create(context.Background(), Instance{Name: "exp", VersionID: "1.20.4", Isolated: true}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(m.VersionsRoot(), "exp")
	for i := 0; i < 20; i++ {
		path := filepath.Join(dir, "mods", string(rune('a'+i))+".jar")
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dest := filepath.Join(t.TempDir(), "out.zip")
	var mu sync.Mutex
	inCallback := false
	count := 0
	var lastDone int
	onProgress := func(p ExportProgress) {
		mu.Lock()
		defer mu.Unlock()
		if inCallback {
			t.Error("进度回调并发重入")
		}
		inCallback = true
		defer func() { inCallback = false }()
		if p.Done < lastDone {
			t.Errorf("Done 倒退: %d < %d", p.Done, lastDone)
		}
		lastDone = p.Done
		count++
	}
	if err := m.Export(context.Background(), "exp", dest, ExportOptions{IncludeMods: true}, onProgress); err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		t.Fatal("进度回调未触发")
	}
}

func TestExportCancelRemovesPart(t *testing.T) {
	m := newManager(t)
	if _, err := m.Create(context.Background(), Instance{Name: "exp", VersionID: "1.20.4", Isolated: true}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(m.VersionsRoot(), "exp")
	for i := 0; i < 50; i++ {
		if err := os.WriteFile(filepath.Join(dir, "f"+string(rune('a'+i%26))+string(rune('0'+i/26))+".txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	dest := filepath.Join(t.TempDir(), "out.zip")
	err := m.Export(ctx, "exp", dest, ExportOptions{}, func(p ExportProgress) {
		if p.Done >= 2 {
			cancel()
		}
	})
	if !isCanceled(err) {
		t.Fatalf("取消导出应返回 ctx 错误: %v", err)
	}
	if _, err := os.Stat(dest + ".part"); !os.IsNotExist(err) {
		t.Fatal("取消后 .part 应被清理")
	}
}

func zipNames(t *testing.T, path string) []string {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var out []string
	for _, f := range zr.File {
		out = append(out, f.Name)
	}
	return out
}

func assertContains(t *testing.T, names []string, want ...string) {
	t.Helper()
	set := map[string]bool{}
	for _, n := range names {
		set[n] = true
	}
	for _, w := range want {
		if !set[w] {
			t.Errorf("zip 缺少 %q，实际 %v", w, names)
		}
	}
}

func assertNotContains(t *testing.T, names []string, unwanted ...string) {
	t.Helper()
	for _, n := range names {
		for _, u := range unwanted {
			if n == u {
				t.Errorf("zip 不应包含 %q", u)
			}
		}
	}
}

func isCanceled(err error) bool {
	return err != nil && (errors.Is(err, context.Canceled) || containsSubstring(err.Error(), "canceled"))
}
