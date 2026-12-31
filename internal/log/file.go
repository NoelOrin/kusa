package log

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// File 是按大小轮转的日志文件，实现 io.Writer 与 io.Closer。
// 每次写入前检查上限，超出则关闭当前文件并打开新的时间戳文件。
type File struct {
	dir, prefix string
	maxBytes    int64

	mu   sync.Mutex
	f    *os.File
	path string
	size int64
	seq  int
}

// OpenFile 在 dir 下打开 prefix-<时间戳>.log；maxBytes <= 0 时使用 MaxFileBytes。
func OpenFile(dir, prefix string, maxBytes int64) (*File, error) {
	if maxBytes <= 0 {
		maxBytes = MaxFileBytes
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("log: 创建日志目录失败: %w", err)
	}
	f := &File{dir: dir, prefix: prefix, maxBytes: maxBytes}
	if err := f.open(time.Now()); err != nil {
		return nil, err
	}
	return f, nil
}

// Write 写入一行日志，必要时先轮转。
func (f *File) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.f == nil {
		return 0, os.ErrClosed
	}
	if f.size > 0 && f.size+int64(len(p)) > f.maxBytes {
		if err := f.rotate(time.Now()); err != nil {
			return 0, err
		}
	}
	n, err := f.f.Write(p)
	f.size += int64(n)
	return n, err
}

// Close 关闭当前日志文件，可重复调用。
func (f *File) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.f == nil {
		return nil
	}
	err := f.f.Close()
	f.f = nil
	return err
}

// Path 返回当前活跃日志文件路径。
func (f *File) Path() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.path
}

func (f *File) rotate(now time.Time) error {
	if err := f.f.Close(); err != nil {
		return err
	}
	f.f = nil
	return f.open(now)
}

func (f *File) open(now time.Time) error {
	name := f.prefix + "-" + now.Format("20060102-150405") + ".log"
	for {
		path := filepath.Join(f.dir, name)
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if os.IsExist(err) {
			f.seq++
			name = fmt.Sprintf("%s-%s-%d.log", f.prefix, now.Format("20060102-150405"), f.seq)
			continue
		}
		if err != nil {
			return fmt.Errorf("log: 打开日志文件 %s 失败: %w", path, err)
		}
		f.f, f.path, f.size = file, path, 0
		return nil
	}
}
