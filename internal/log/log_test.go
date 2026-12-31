package log

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLevelVarSwitchesDynamically(t *testing.T) {
	var buf bytes.Buffer
	level := LevelVar(Info)
	logger := New(&buf, level)
	logger.Debug("hidden")
	logger.Info("shown")
	level.Set(Debug)
	logger.Debug("visible")
	out := buf.String()
	if strings.Contains(out, "hidden") || !strings.Contains(out, "shown") || !strings.Contains(out, "visible") {
		t.Fatalf("动态级别切换异常: %q", out)
	}
	if OrDiscard(nil).Enabled(context.Background(), slog.LevelDebug) {
		t.Fatal("OrDiscard(nil) 应丢弃全部日志")
	}
}

func TestRotatingFile(t *testing.T) {
	dir := t.TempDir()
	f, err := OpenFile(dir, "launcher", 40)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	for i := 0; i < 6; i++ {
		if _, err := f.Write([]byte("line-" + string(rune('0'+i)) + "-0123456789\n")); err != nil {
			t.Fatalf("Write: %v", err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	matches, err := filepath.Glob(filepath.Join(dir, "launcher-*.log"))
	if err != nil || len(matches) < 2 {
		t.Fatalf("期望轮转出多个文件，得到 %v err=%v", matches, err)
	}
	var all string
	for _, p := range matches {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		all += string(data)
	}
	for i := 0; i < 6; i++ {
		if !strings.Contains(all, "line-"+string(rune('0'+i))) {
			t.Fatalf("轮转丢失第 %d 行: %q", i, all)
		}
	}
}

func TestPruneByAgeAndTotalSize(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	files := map[string]time.Time{
		"launcher-old.log":    now.AddDate(0, 0, -10),
		"session-mid.log":     now.AddDate(0, 0, -2),
		"launcher-active.log": now,
		"crash-1.json":        now.AddDate(0, 0, -1),
	}
	for name, mt := range files {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(strings.Repeat("x", 100)), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	active := filepath.Join(dir, "launcher-active.log")
	if err := Prune(dir, now, 7, 250, active); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "launcher-old.log")); !os.IsNotExist(err) {
		t.Fatal("过期日志应被删除")
	}
	if _, err := os.Stat(active); err != nil {
		t.Fatal("活跃日志必须保留")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, e := range entries {
		info, _ := e.Info()
		total += int(info.Size())
	}
	if total > 250 {
		t.Fatalf("保留容量超限: %d > 250", total)
	}
}

func TestScrub(t *testing.T) {
	text := `token=secret-abc "accessToken": "jwt-value" password=123456 home=/Users/alice/.kusa`
	got := Scrub(text, "/Users/alice", "secret-abc")
	for _, want := range []string{"token=***", `"accessToken": "***"`, "password: ***", "home=~/.kusa"} {
		if !strings.Contains(got, want) {
			t.Fatalf("缺少脱敏结果 %q: %q", want, got)
		}
	}
	if strings.Contains(got, "jwt-value") || strings.Contains(got, "123456") {
		t.Fatalf("机密未脱敏: %q", got)
	}
}

func TestExportDirSortedAndScrubbed(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "session-b.log"), []byte("password=xyz\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "session-a.log"), []byte("hello /Users/alice\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "export.txt")
	if err := ExportDir(dir, dest, "/Users/alice"); err != nil {
		t.Fatalf("ExportDir: %v", err)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if !strings.Contains(got, "===== session-a.log =====") || !strings.Contains(got, "===== session-b.log =====") {
		t.Fatalf("缺少文件分隔: %q", got)
	}
	if strings.Index(got, "session-a.log") > strings.Index(got, "session-b.log") {
		t.Fatalf("导出未按时间/名称排序: %q", got)
	}
	if strings.Contains(got, "xyz") || strings.Contains(got, "/Users/alice") || strings.Contains(got, ".hidden") {
		t.Fatalf("导出未脱敏或包含隐藏文件: %q", got)
	}
}
func TestScrubWriter(t *testing.T) {
	var buf bytes.Buffer
	w := NewScrubWriter(&buf, "/Users/alice", "initial-secret")
	_, _ = w.Write([]byte("msg=\"initial-secret\" home=/Users/alice\n"))
	w.SetSecrets("rotated-secret")
	_, _ = w.Write([]byte("msg=\"rotated-secret\"\n"))
	out := buf.String()
	if strings.Contains(out, "initial-secret") || strings.Contains(out, "rotated-secret") || strings.Contains(out, "/Users/alice") {
		t.Fatalf("写入未脱敏: %q", out)
	}
}
