package log

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ExportDir 将 dir 中的日志文件按名称（时间戳前缀）排序合并到 dest 并统一脱敏。
// 隐藏文件、子目录以及 dest 自身会被跳过。
func ExportDir(dir, dest, home string, secrets ...string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("log: 读取日志目录失败: %w", err)
	}
	destAbs, _ := filepath.Abs(dest)
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		abs, _ := filepath.Abs(filepath.Join(dir, entry.Name()))
		if destAbs != "" && abs == destAbs {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	out, err := os.Create(dest)
	if err != nil {
		return fmt.Errorf("log: 创建日志导出文件失败: %w", err)
	}
	w := bufio.NewWriter(out)
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			_ = out.Close()
			return fmt.Errorf("log: 读取日志 %s 失败: %w", name, err)
		}
		fmt.Fprintf(w, "===== %s =====\n%s\n", name, Scrub(string(data), home, secrets...))
	}
	if err := w.Flush(); err != nil {
		_ = out.Close()
		return fmt.Errorf("log: 写入日志导出文件失败: %w", err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("log: 关闭日志导出文件失败: %w", err)
	}
	return nil
}
