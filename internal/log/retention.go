package log

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Prune 按天数与总容量清理 dir 中的日志；protected（当前活跃日志）始终保留。
// retainDays <= 0 表示不按天数清理；maxBytes <= 0 表示不按容量清理。
// 按修改时间从旧到新删除，返回删除过程中的错误聚合。
func Prune(dir string, now time.Time, retainDays int, maxBytes int64, protected string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	type candidate struct {
		path    string
		info    os.FileInfo
		expired bool
	}
	var candidates []candidate
	var total int64
	protectedAbs, _ := filepath.Abs(protected)
	cutoff := now.AddDate(0, 0, -retainDays)
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		abs, _ := filepath.Abs(path)
		if protectedAbs != "" && abs == protectedAbs {
			total += info.Size()
			continue
		}
		expired := retainDays > 0 && info.ModTime().Before(cutoff)
		candidates = append(candidates, candidate{path: path, info: info, expired: expired})
		total += info.Size()
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].info.ModTime().Equal(candidates[j].info.ModTime()) {
			return candidates[i].path < candidates[j].path
		}
		return candidates[i].info.ModTime().Before(candidates[j].info.ModTime())
	})
	var errs []error
	for _, c := range candidates {
		if !c.expired && (maxBytes <= 0 || total <= maxBytes) {
			break
		}
		if err := os.Remove(c.path); err != nil && !os.IsNotExist(err) {
			errs = append(errs, err)
			continue
		}
		total -= c.info.Size()
	}
	return errors.Join(errs...)
}
