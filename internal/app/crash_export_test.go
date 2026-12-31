package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/ui"
)

func TestCmdExportCrashReportSingleFile(t *testing.T) {
	a, fake := newTestApp(t)
	home, _ := os.UserHomeDir()
	gameDir := t.TempDir()
	logPath := filepath.Join(gameDir, "session.log")
	logBody := "line1\n--accessToken secret-token\npath " + home + "/game\nlast line\n"
	if err := os.WriteFile(logPath, []byte(logBody), 0o600); err != nil {
		t.Fatal(err)
	}
	crashReportPath := filepath.Join(gameDir, "crash-2026-01-01.txt")
	if err := os.WriteFile(crashReportPath, []byte("---- Minecraft Crash Report ----\njava.lang.OutOfMemoryError\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	req := ui.CrashReportRequest{
		Instance: "survival", Reason: "java.lang.OutOfMemoryError: Java heap space", At: 1700000000,
		Cause: "out_of_memory", Evidence: []string{"java.lang.OutOfMemoryError: Java heap space"},
		LogPath: logPath, CrashReportPath: crashReportPath,
	}
	dest, err := a.cmdExportCrashReport(context.Background(), req)
	if err != nil {
		t.Fatalf("cmdExportCrashReport: %v", err)
	}
	if !strings.HasPrefix(dest, a.LogsDir) || !strings.HasSuffix(dest, ".txt") {
		t.Fatalf("导出路径 = %q", dest)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"kusa 崩溃报告", "survival", "out_of_memory", "Java heap space", "last line", "游戏崩溃报告", "Minecraft Crash Report"} {
		if !strings.Contains(text, want) {
			t.Fatalf("导出报告缺少 %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "secret-token") || (home != "" && strings.Contains(text, home)) {
		t.Fatalf("报告未脱敏:\n%s", text)
	}
	if !strings.Contains(text, "accessToken: ***") {
		t.Fatalf("凭据字段未替换为 ***:\n%s", text)
	}
	// 重复导出不能覆盖已有文件。
	dest2, err := a.cmdExportCrashReport(context.Background(), req)
	if err != nil {
		t.Fatalf("second cmdExportCrashReport: %v", err)
	}
	if dest2 == dest {
		t.Fatalf("重复导出覆盖了同一路径: %q", dest)
	}
	var copied string
	a.Platform = &obsFakeOS{fakeOS: fake, clipboard: copied}
	if err := a.cmdCopyCrashReport(context.Background(), req); err != nil {
		t.Fatalf("cmdCopyCrashReport: %v", err)
	}
	clip := a.Platform.(*obsFakeOS).clipboard
	if !strings.Contains(clip, "Minecraft Crash Report") || !strings.Contains(clip, "last line") {
		t.Fatalf("复制的崩溃日志内容不完整: %q", clip)
	}
}
