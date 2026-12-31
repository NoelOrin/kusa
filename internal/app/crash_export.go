package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/NoelOrin/kusa/internal/log"
	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/ui"
)

// crashLogTailLines 是崩溃诊断文本中保留的游戏日志尾部行数。
const crashLogTailLines = 2000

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

// crashReportContent 生成完整崩溃诊断文本：摘要 + 游戏崩溃报告 + 游戏日志尾部。
// 复制与导出共用这一份内容，且统一脱敏用户主目录与凭据字段。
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
	if req.CrashReportPath != "" {
		fmt.Fprintf(&b, "崩溃报告文件: %s\n", req.CrashReportPath)
		if data, err := os.ReadFile(req.CrashReportPath); err == nil && len(data) > 0 {
			b.WriteString("\n===== 游戏崩溃报告 =====\n")
			b.Write(data)
			if !strings.HasSuffix(string(data), "\n") {
				b.WriteString("\n")
			}
		}
	}
	if tail := readLogTail(req.LogPath, crashLogTailLines); tail != "" {
		b.WriteString("\n===== 游戏日志（尾部）=====\n")
		b.WriteString(tail)
		b.WriteString("\n")
	}
	return log.Scrub(b.String(), home)
}

// cmdCopyCrashReport 把完整崩溃诊断文本写入剪贴板。
func (a *App) cmdCopyCrashReport(ctx context.Context, req ui.CrashReportRequest) error {
	if a.Platform == nil {
		return fmt.Errorf("platform: %w", platform.ErrUnsupported)
	}
	home, _ := os.UserHomeDir()
	return a.Platform.SetText(ctx, a.crashReportContent(req, home))
}

// cmdExportCrashReport 把完整崩溃诊断文本保存为 logs/ 下的单个文本文件并返回路径。
func (a *App) cmdExportCrashReport(ctx context.Context, req ui.CrashReportRequest) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("app: 导出崩溃报告已取消: %w", err)
	}
	home, _ := os.UserHomeDir()
	body := a.crashReportContent(req, home)
	if err := os.MkdirAll(a.LogsDir, 0o700); err != nil {
		return "", fmt.Errorf("app: 创建日志目录失败: %w", err)
	}
	dest, err := writeCrashExport(a.LogsDir, req, body)
	if err != nil {
		return "", err
	}
	return dest, nil
}

// writeCrashExport 生成不覆盖已有文件的时间戳文件名并写入内容。
func writeCrashExport(dir string, req ui.CrashReportRequest, body string) (string, error) {
	base := fmt.Sprintf("crash-%s-%d", safeFileComponent(req.Instance), req.At)
	for i := 0; i < 100; i++ {
		name := base + ".txt"
		if i > 0 {
			name = fmt.Sprintf("%s-%d.txt", base, i)
		}
		path := filepath.Join(dir, name)
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("app: 创建崩溃报告失败: %w", err)
		}
		if _, err := file.WriteString(body); err != nil {
			_ = file.Close()
			return "", fmt.Errorf("app: 写入崩溃报告失败: %w", err)
		}
		if err := file.Close(); err != nil {
			return "", fmt.Errorf("app: 关闭崩溃报告失败: %w", err)
		}
		return path, nil
	}
	return "", fmt.Errorf("app: 无法生成不重复的崩溃报告文件名")
}

// safeFileComponent 把实例名转为可用的文件名片段。
func safeFileComponent(name string) string {
	s := strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '_'
		}
		if r < 0x20 {
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
	if s == "" {
		return "instance"
	}
	return s
}
