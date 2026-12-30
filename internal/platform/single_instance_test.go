package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestAcquireFileLockExclusive(t *testing.T) {
	dir := t.TempDir()
	release, err := acquireFileLock(context.Background(), dir, "kusa")
	if err != nil {
		t.Fatalf("首次 Acquire 失败: %v", err)
	}
	if _, err := acquireFileLock(context.Background(), dir, "kusa"); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("第二次 Acquire err = %v, want ErrAlreadyRunning", err)
	}
	if err := release(); err != nil {
		t.Fatalf("release() err = %v", err)
	}
	release2, err := acquireFileLock(context.Background(), dir, "kusa")
	if err != nil {
		t.Fatalf("释放后再次 Acquire 失败: %v", err)
	}
	if err := release2(); err != nil {
		t.Fatalf("release2() err = %v", err)
	}
}

func TestAcquireFileLockConcurrent(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	var mu sync.Mutex
	success := 0
	already := 0
	var releases []func() error
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			release, err := acquireFileLock(context.Background(), dir, "kusa")
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				success++
				releases = append(releases, release)
			} else if errors.Is(err, ErrAlreadyRunning) {
				already++
			}
		}()
	}
	wg.Wait()
	if success != 1 || already != 7 {
		t.Fatalf("并发 Acquire: success=%d already=%d, want 1/7", success, already)
	}
	for _, release := range releases {
		if err := release(); err != nil {
			t.Fatalf("release() err = %v", err)
		}
	}
}

func TestAcquireFileLockStalePID(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "kusa-kusa.lock")
	if err := os.WriteFile(path, []byte("99999999"), 0600); err != nil {
		t.Fatal(err)
	}
	release, err := acquireFileLock(context.Background(), dir, "kusa")
	if err != nil {
		t.Fatalf("陈旧锁应被回收，err = %v", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
}

func TestAcquireFileLockRejectsInvalidName(t *testing.T) {
	if _, err := acquireFileLock(context.Background(), t.TempDir(), ""); err == nil {
		t.Fatal("空名称应报错")
	}
	if _, err := acquireFileLock(context.Background(), t.TempDir(), "../escape"); err == nil {
		t.Fatal("含路径分隔符的名称应报错")
	}
}

func TestSingleInstanceOnCurrentPlatform(t *testing.T) {
	if Current().Name() != "darwin" {
		t.Skip("锁文件单实例真机测试仅 macOS 可写数据目录")
	}
	release, err := darwinOS{}.Acquire(context.Background(), fmt.Sprintf("test-%d", os.Getpid()))
	if err != nil {
		t.Fatalf("Acquire() err = %v", err)
	}
	if err := release(); err != nil {
		t.Fatalf("release() err = %v", err)
	}
}
