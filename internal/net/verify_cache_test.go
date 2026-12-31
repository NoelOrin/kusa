package net

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestVerifyCacheSkipsRehashOfUnchangedFile(t *testing.T) {
	body := []byte("verify-cache-payload")
	dest := filepath.Join(t.TempDir(), "lib.jar")
	if err := os.WriteFile(dest, body, 0o644); err != nil {
		t.Fatal(err)
	}
	task := Task{Dest: dest, Size: int64(len(body)), SHA1: sha1Hex(body)}
	cachePath := filepath.Join(t.TempDir(), "cache", "verify.json")

	first := New(1)
	first.VerifyCachePath = cachePath
	if err := first.Download(context.Background(), task); err != nil {
		t.Fatalf("首次校验失败: %v", err)
	}
	first.FlushVerifyCache()
	if _, err := os.Stat(cachePath); err != nil {
		t.Fatalf("校验缓存未落盘: %v", err)
	}

	// 篡改内容但保持大小与修改时间不变：命中缓存时不再读盘算哈希。
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, []byte("tampered-content!!!!"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(dest, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}

	second := New(1)
	second.VerifyCachePath = cachePath
	if err := second.Download(context.Background(), task); err != nil {
		t.Fatalf("命中缓存应跳过重新校验，不应走向网络: %v", err)
	}

	// 修改时间变化后缓存失效，重新算哈希发现内容不符，需要下载（无可用地址时报错）。
	later := info.ModTime().Add(2 * time.Second)
	if err := os.Chtimes(dest, later, later); err != nil {
		t.Fatal(err)
	}
	if err := second.Download(context.Background(), task); err == nil {
		t.Fatal("修改时间变化后应重新校验并发现内容不符")
	}
}

func TestVerifyCacheRecordsDownloadedFile(t *testing.T) {
	body := []byte("downloaded-payload")
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write(body)
	}))
	dest := filepath.Join(t.TempDir(), "a.jar")
	cachePath := filepath.Join(t.TempDir(), "verify.json")
	task := Task{URL: srv.URL, Dest: dest, Size: int64(len(body)), SHA1: sha1Hex(body)}

	d := New(1)
	d.VerifyCachePath = cachePath
	if err := d.Download(context.Background(), task); err != nil {
		t.Fatalf("下载失败: %v", err)
	}
	d.FlushVerifyCache()
	srv.Close()

	// 下载成功后写入缓存：换一个下载器实例也不再联网或读盘校验。
	reloaded := New(1)
	reloaded.VerifyCachePath = cachePath
	if err := reloaded.Download(context.Background(), task); err != nil {
		t.Fatalf("命中下载后写入的缓存不应联网: %v", err)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("请求次数 = %d, want 1", got)
	}
}
