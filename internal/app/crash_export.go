package app

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/NoelOrin/kusa/internal/ui"
)

var crashSecretPattern = regexp.MustCompile(`(?i)(access[_-]?token|authorization|refresh[_-]?token)\s*[:=]?\s*[^\s"']+`)

// scrubCrashText 对导出文本做基本脱敏：替换用户主目录与凭据字段。
func scrubCrashText(text, home string) string {
	if home != "" {
		text = strings.ReplaceAll(text, home, "~")
	}
	return crashSecretPattern.ReplaceAllString(text, "$1: ***")
}

// readLogTail 读取日志文件末尾最多 maxLines 行；文件不存在或为空时返回空串。
func readLogTail(path string, maxLines int) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return ""
	}
	lines := strings.Split(strings.TrimRight(string(data), "\r\n"), "\n")
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return strings.Join(lines, "\n")
}

// crashReportContent 生成崩溃报告正文（不含日志摘录）。
func (a *App) crashReportContent(req ui.CrashReportRequest, home string) string {
	var b strings.Builder
	b.WriteString("kusa 崩溃报告\n")
	fmt.Fprintf(&b, "启动器版本: %s\n", a.Version)
	fmt.Fprintf(&b, "时间: %s\n", time.Unix(req.At, 0).Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "实例: %s\n", req.Instance)
	fmt.Fprintf(&b, "原因分类: %s\n", req.Cause)
	fmt.Fprintf(&b, "原因摘要: %s\n", req.Reason)
	if len(req.Evidence) > 0 {
		b.WriteString("\n诊断证据:\n")
		for _, ev := range req.Evidence {
			fmt.Fprintf(&b, "- %s\n", ev)
		}
	}
	if req.LogPath != "" {
		fmt.Fprintf(&b, "\n日志文件: %s\n", req.LogPath)
	}
	return scrubCrashText(b.String(), home)
}

// cmdExportCrashReport 导出崩溃报告：.zip 为目标时同时写入报告与日志摘录，否则写单个文本文件。
func (a *App) cmdExportCrashReport(ctx context.Context, req ui.CrashReportRequest, dest string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("app: 导出崩溃报告已取消: %w", err)
	}
	if strings.TrimSpace(dest) == "" {
		return fmt.Errorf("app: 崩溃报告导出路径不能为空")
	}
	home, _ := os.UserHomeDir()
	report := a.crashReportContent(req, home)
	tail := scrubCrashText(readLogTail(req.LogPath, 200), home)
	if strings.HasSuffix(strings.ToLower(dest), ".zip") {
		return writeCrashZip(dest, report, tail)
	}
	body := report
	if tail != "" {
		body += "\n===== 游戏日志（尾部）=====\n" + tail + "\n"
	}
	if err := os.WriteFile(dest, []byte(body), 0o644); err != nil {
		return fmt.Errorf("app: 写入崩溃报告失败: %w", err)
	}
	return nil
}

// writeCrashZip 把崩溃报告与日志摘录打包为 zip。
func writeCrashZip(dest, report, tail string) error {
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("app: 创建崩溃报告目录失败: %w", err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, content string) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write([]byte(content))
		return err
	}
	if err := add("crash-report.txt", report); err != nil {
		zw.Close()
		return fmt.Errorf("app: 写入崩溃报告压缩包失败: %w", err)
	}
	if err := add("game-log.txt", tail); err != nil {
		zw.Close()
		return fmt.Errorf("app: 写入崩溃报告压缩包失败: %w", err)
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("app: 完成崩溃报告压缩包失败: %w", err)
	}
	if err := os.WriteFile(dest, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("app: 写入崩溃报告压缩包失败: %w", err)
	}
	return nil
}
