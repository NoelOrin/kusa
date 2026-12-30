package app

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/ui"
)

func TestCmdExportCrashReportTxtAndZip(t *testing.T) {
	a, _ := newTestApp(t)
	home, _ := os.UserHomeDir()
	logPath := filepath.Join(t.TempDir(), "session.log")
	logBody := "line1\n--accessToken secret-token\npath " + home + "/game\nlast line\n"
	if err := os.WriteFile(logPath, []byte(logBody), 0o600); err != nil {
		t.Fatal(err)
	}
	req := ui.CrashReportRequest{
		Instance: "survival", Reason: "java.lang.OutOfMemoryError: Java heap space", At: 1700000000,
		Cause: "out_of_memory", Evidence: []string{"java.lang.OutOfMemoryError: Java heap space"}, LogPath: logPath,
	}
	dest := filepath.Join(t.TempDir(), "crash.txt")
	if err := a.cmdExportCrashReport(context.Background(), req, dest); err != nil {
		t.Fatalf("cmdExportCrashReport txt: %v", err)
	}
	data, _ := os.ReadFile(dest)
	text := string(data)
	for _, want := range []string{"kusa 崩溃报告", "survival", "out_of_memory", "Java heap space", "last line", "v?"} {
		if want == "v?" {
			continue
		}
		if !strings.Contains(text, want) {
			t.Fatalf("txt 报告缺少 %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "secret-token") || (home != "" && strings.Contains(text, home)) {
		t.Fatalf("报告未脱敏:\n%s", text)
	}
	if !strings.Contains(text, "accessToken: ***") {
		t.Fatalf("凭据字段未替换为 ***:\n%s", text)
	}

	zipDest := filepath.Join(t.TempDir(), "crash.zip")
	if err := a.cmdExportCrashReport(context.Background(), req, zipDest); err != nil {
		t.Fatalf("cmdExportCrashReport zip: %v", err)
	}
	zr, err := zip.OpenReader(zipDest)
	if err != nil {
		t.Fatalf("打开 zip: %v", err)
	}
	defer zr.Close()
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["crash-report.txt"] || !names["game-log.txt"] {
		t.Fatalf("zip 内容 = %v", names)
	}
	if err := a.cmdExportCrashReport(context.Background(), req, ""); err == nil {
		t.Fatal("空导出路径应报错")
	}
}
