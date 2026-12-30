package launch

import (
	"os"
	"path/filepath"
	"strings"
)

// snapshotCrashReports 记录启动前已存在的崩溃报告文件名，用于识别会话期间新增的报告。
func snapshotCrashReports(gameDir string) map[string]bool {
	existing := make(map[string]bool)
	if gameDir == "" {
		return existing
	}
	entries, err := os.ReadDir(filepath.Join(gameDir, "crash-reports"))
	if err != nil {
		return existing
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".txt") {
			existing[e.Name()] = true
		}
	}
	return existing
}

// crashReportTail 读取会话期间新增的最新崩溃报告尾部若干行。
func crashReportTail(gameDir string, baseline map[string]bool) []string {
	if gameDir == "" {
		return nil
	}
	dir := filepath.Join(gameDir, "crash-reports")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	newest := ""
	var newestModTime int64
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".txt") {
			continue
		}
		if baseline[e.Name()] {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if newest == "" || info.ModTime().UnixNano() > newestModTime {
			newest = e.Name()
			newestModTime = info.ModTime().UnixNano()
		}
	}
	if newest == "" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(dir, newest))
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimRight(string(data), "\r\n"), "\n")
	const maxTailLines = 200
	if len(lines) > maxTailLines {
		lines = lines[len(lines)-maxTailLines:]
	}
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], "\r")
	}
	return lines
}
