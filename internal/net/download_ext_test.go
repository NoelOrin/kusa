package net

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/net/quota"
)

func TestDownloadFallsBackWhenPrimaryReturns500(t *testing.T) {
	body := []byte("from backup")
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer primary.Close()
	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer backup.Close()

	dest := filepath.Join(t.TempDir(), "fallback.bin")
	err := New(1).Download(context.Background(), Task{
		URL:     primary.URL,
		Mirrors: []string{backup.URL},
		Dest:    dest,
		SHA1:    sha1Hex(body),
	})
	if err != nil {
		t.Fatalf("主源 500 应回退备用源: %v", err)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != string(body) {
		t.Fatalf("内容 = %q", got)
	}
}

func TestDownloadSourcesFieldTakesPrecedence(t *testing.T) {
	body := []byte("explicit sources")
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer good.Close()
	dead := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	deadURL := dead.URL
	dead.Close()

	dest := filepath.Join(t.TempDir(), "sources.bin")
	err := New(1).Download(context.Background(), Task{
		URL:     deadURL,
		Mirrors: []string{deadURL},
		Sources: []string{deadURL, good.URL},
		Dest:    dest,
	})
	if err != nil {
		t.Fatalf("Sources 应优先于 URL/Mirrors: %v", err)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != string(body) {
		t.Fatalf("内容 = %q", got)
	}
}

func TestDownloadRangeLargeFileAndSerializedProgress(t *testing.T) {
	body := make([]byte, 5*1024*1024)
	for i := range body {
		body[i] = byte((i * 17) % 251)
	}
	sum := sha1.Sum(body)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var start, end int
		if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &start, &end); err != nil {
			_, _ = w.Write(body)
			return
		}
		if end >= len(body) {
			end = len(body) - 1
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(body)))
		w.Header().Set("Content-Length", fmt.Sprintf("%d", end-start+1))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(body[start : end+1])
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "large.bin")
	var active, peak, emits atomic.Int64
	var bytesDone atomic.Int64
	err := New(8).Download(context.Background(), Task{
		URL:  srv.URL,
		Dest: dest,
		SHA1: hex.EncodeToString(sum[:]),
		Size: int64(len(body)),
		OnProgress: func(p Progress) {
			cur := active.Add(1)
			for {
				old := peak.Load()
				if cur <= old || peak.CompareAndSwap(old, cur) {
					break
				}
			}
			bytesDone.Store(p.BytesDone)
			time.Sleep(time.Millisecond)
			active.Add(-1)
			emits.Add(1)
		},
	})
	if err != nil {
		t.Fatalf("大文件 Range 下载失败: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || len(got) != len(body) {
		t.Fatalf("读取结果失败: len=%d, err=%v", len(got), err)
	}
	for i := range got {
		if got[i] != body[i] {
			t.Fatalf("偏移 %d 内容不一致", i)
		}
	}
	if peak.Load() != 1 {
		t.Fatalf("OnProgress 应串行，峰值并发 = %d", peak.Load())
	}
	if emits.Load() == 0 || bytesDone.Load() != int64(len(body)) {
		t.Fatalf("进度未上报完整: emits=%d, bytes=%d", emits.Load(), bytesDone.Load())
	}
}

func TestDownloadCancelRemovesPart(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("partial"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "cancel.bin")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- New(1).Download(ctx, Task{URL: srv.URL, Dest: dest})
	}()
	time.Sleep(80 * time.Millisecond)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("取消应返回 context.Canceled, got %v", err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("取消不应留下正式文件")
	}
	if _, err := os.Stat(dest + ".part"); err != nil {
		t.Fatalf("取消应保留 .part 以供重试续传: %v", err)
	}
}

func TestDownloaderCancel(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()

	d := New(1)
	dest := filepath.Join(t.TempDir(), "cancel2.bin")
	done := make(chan error, 1)
	go func() {
		done <- d.Download(context.Background(), Task{URL: srv.URL, Dest: dest})
	}()
	<-started
	d.Cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Downloader.Cancel 应中断下载, got %v", err)
	}
}

func TestDownloadUsesLimiterSpeed(t *testing.T) {
	body := []byte("speed test")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	lim := quota.NewLimiter(4, 4, 0)
	d := New(1)
	d.Limiter = lim
	dest := filepath.Join(t.TempDir(), "speed.bin")
	var mu sync.Mutex
	var snapshots []Progress
	if err := d.Download(context.Background(), Task{
		URL:  srv.URL,
		Dest: dest,
		OnProgress: func(p Progress) {
			mu.Lock()
			snapshots = append(snapshots, p)
			mu.Unlock()
		},
	}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(snapshots) == 0 {
		t.Fatal("未发出进度快照")
	}
	last := snapshots[len(snapshots)-1]
	if last.Done != 1 || last.Total != 1 || last.BytesDone != int64(len(body)) {
		t.Fatalf("末次进度 = %+v", last)
	}
}
