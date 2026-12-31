package install

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	dl "github.com/NoelOrin/kusa/internal/net"
)

// Progress 是一次安装的进度快照。
type Progress struct {
	// Done 是已完成的任务数。
	Done int
	// Total 是任务总数。
	Total int
}

// Execute 按 plan 下载全部文件并解压 native。
//
// onProgress 可为 nil；它会被并发调用，调用方需自行同步。
// 任一下载失败即返回，已完成的文件保留（下次会跳过）。
func Execute(ctx context.Context, plan Plan, d *dl.Downloader, onProgress func(Progress)) error {
	total := len(plan.Tasks)
	var (
		mu   sync.Mutex
		done int
	)

	if err := runConcurrently(ctx, plan.Tasks, d.Concurrency, func(task dl.Task) error {
		if err := d.Download(ctx, task); err != nil {
			return err
		}
		if onProgress != nil {
			mu.Lock()
			done++
			snapshot := Progress{Done: done, Total: total}
			mu.Unlock()
			onProgress(snapshot)
		}
		return nil
	}); err != nil {
		return err
	}

	// native 需要解压到 versions/<id>/natives。
	nativesDir := filepath.Join(plan.Layout.versionDir(), "natives")
	if err := os.MkdirAll(nativesDir, 0o755); err != nil {
		return fmt.Errorf("install: 创建 native 目录失败: %w", err)
	}
	for _, n := range plan.Natives {
		if err := extractNative(n, nativesDir); err != nil {
			return err
		}
	}
	return nil
}

// runConcurrently 用固定大小的工作池处理 tasks，遇到第一个错误即取消。
func runConcurrently(ctx context.Context, tasks []dl.Task, workers int, fn func(dl.Task) error) error {
	if workers < 1 {
		workers = 1
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan dl.Task)
	var (
		wg       sync.WaitGroup
		once     sync.Once
		firstErr error
	)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for task := range jobs {
				if err := fn(task); err != nil {
					once.Do(func() {
						firstErr = err
						cancel()
					})
					return
				}
			}
		}()
	}

feed:
	for _, task := range tasks {
		select {
		case jobs <- task:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()

	return firstErr
}

// extractNative 把 native jar 里的文件解到 destDir，跳过 exclude 里的条目。
//
// 已有同名文件直接覆盖：native 库版本变了就该替换，残留旧文件会导致
// UnsatisfiedLinkError。
func extractNative(n Native, destDir string) error {
	r, err := zip.OpenReader(n.JarPath)
	if err != nil {
		return fmt.Errorf("install: 打开 native %s 失败: %w", n.JarPath, err)
	}
	defer r.Close()

	excluded := func(name string) bool {
		for _, ex := range n.Exclude {
			if strings.HasPrefix(name, ex) {
				return true
			}
		}
		return false
	}
	if nativeUpToDate(n.JarPath, r.File, destDir, excluded) {
		return nil
	}

	for _, f := range r.File {
		if f.FileInfo().IsDir() || excluded(f.Name) {
			continue
		}
		if err := extractOne(f, destDir); err != nil {
			return err
		}
	}
	return nil
}

// nativeUpToDate 判断 destDir 里已解压的 native 是否齐全且不早于 jar。
// 启动 preflight 每次都会走到解压，文件已是最新时跳过重写，避免重复的磁盘写入。
func nativeUpToDate(jarPath string, files []*zip.File, destDir string, excluded func(string) bool) bool {
	jarInfo, err := os.Stat(jarPath)
	if err != nil {
		return false
	}
	for _, f := range files {
		if f.FileInfo().IsDir() || excluded(f.Name) {
			continue
		}
		clean := filepath.Clean(f.Name)
		if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			// 可疑条目交给 extractOne 拒绝，不在快速路径放过。
			return false
		}
		info, err := os.Stat(filepath.Join(destDir, clean))
		if err != nil || info.IsDir() || info.Size() != int64(f.UncompressedSize64) {
			return false
		}
		if info.ModTime().Before(jarInfo.ModTime()) {
			return false
		}
	}
	return true
}

func extractOne(f *zip.File, destDir string) error {
	// 目录穿越防护：条目名里带 .. 会写到目标目录之外。
	clean := filepath.Clean(f.Name)
	if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return fmt.Errorf("install: 拒绝可疑的 jar 条目 %q", f.Name)
	}

	target := filepath.Join(destDir, clean)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("install: 创建目录失败: %w", err)
	}

	src, err := f.Open()
	if err != nil {
		return fmt.Errorf("install: 读取 %s 失败: %w", f.Name, err)
	}
	defer src.Close()

	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("install: 写入 %s 失败: %w", f.Name, err)
	}

	if _, err := io.Copy(out, src); err != nil {
		out.Close()
		return fmt.Errorf("install: 解压 %s 失败: %w", f.Name, err)
	}
	return out.Close()
}
