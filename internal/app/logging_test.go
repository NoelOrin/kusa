package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/log"
)

func TestLogConfigHotSwitchAndRetention(t *testing.T) {
	a, _ := newTestApp(t)
	if a.logLevel.Level() != log.Info {
		t.Fatalf("默认日志级别 = %v, want Info", a.logLevel.Level())
	}
	cfg := a.configSnapshot()
	cfg.Log = config.LogSettings{Debug: true, RetainDays: 7, MaxSizeMB: 1}
	if err := a.SetConfig(context.Background(), cfg); err != nil {
		t.Fatalf("SetConfig: %v", err)
	}
	if a.logLevel.Level() != log.Debug {
		t.Fatalf("热切换后日志级别 = %v, want Debug", a.logLevel.Level())
	}
	old := filepath.Join(a.LogsDir, "session-old.log")
	if err := os.WriteFile(old, []byte("old log"), 0o600); err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().AddDate(0, 0, -10)
	if err := os.Chtimes(old, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	a.syncLogRetention(cfg.Log)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("过期会话日志未被清理")
	}
	if _, err := os.Stat(a.logFile.Path()); err != nil {
		t.Fatalf("活跃日志文件被误删: %v", err)
	}
}

func TestCmdExportLogsSortedAndScrubbed(t *testing.T) {
	a, _ := newTestApp(t)
	if err := os.WriteFile(filepath.Join(a.LogsDir, "session-b.log"), []byte("password=topsecret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	if err := os.WriteFile(filepath.Join(a.LogsDir, "session-a.log"), []byte("home="+home+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "all.log")
	if err := a.cmdExportLogs(context.Background(), dest); err != nil {
		t.Fatalf("cmdExportLogs: %v", err)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if strings.Index(got, "session-a.log") > strings.Index(got, "session-b.log") {
		t.Fatalf("导出未按时间排序: %q", got)
	}
	if strings.Contains(got, "topsecret") || (home != "" && strings.Contains(got, home)) {
		t.Fatalf("导出未脱敏: %q", got)
	}
}
