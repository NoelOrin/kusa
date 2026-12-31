package net

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDownloadSequentialResumesFromPart(t *testing.T) {
	payload := bytes.Repeat([]byte("abcdefgh"), 20*1024)
	prefix := 80 * 1024
	dest := filepath.Join(t.TempDir(), "resume.bin")
	if err := os.WriteFile(dest+".part", payload[:prefix], 0o644); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var ranges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rh := r.Header.Get("Range")
		mu.Lock()
		ranges = append(ranges, rh)
		mu.Unlock()
		var start int
		if _, err := fmt.Sscanf(rh, "bytes=%d-", &start); err != nil {
			_, _ = w.Write(payload)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(payload)-1, len(payload)))
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)-start))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[start:])
	}))
	defer srv.Close()

	err := New(1).Download(context.Background(), Task{
		URL: srv.URL, Dest: dest, Size: int64(len(payload)), SHA1: sha1Hex(payload),
	})
	if err != nil {
		t.Fatalf("续传失败: %v", err)
	}
	got, _ := os.ReadFile(dest)
	if !bytes.Equal(got, payload) {
		t.Fatal("续传内容不一致")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ranges) != 1 || ranges[0] != fmt.Sprintf("bytes=%d-", prefix) {
		t.Fatalf("Range 请求 = %v，期望从 %d 续传", ranges, prefix)
	}
	if _, err := os.Stat(dest + ".part"); !os.IsNotExist(err) {
		t.Fatalf("成功后应清理 .part: %v", err)
	}
}

func TestDownloadSequentialReconnectsAfterStall(t *testing.T) {
	payload := bytes.Repeat([]byte("0123456789"), 24*1024)
	const partial = 50 * 1024
	origIdle, origDelay := readIdleTimeout, reconnectDelay
	readIdleTimeout = 100 * time.Millisecond
	reconnectDelay = 0
	defer func() { readIdleTimeout, reconnectDelay = origIdle, origDelay }()

	var mu sync.Mutex
	var ranges []string
	var stalled atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rh := r.Header.Get("Range")
		mu.Lock()
		ranges = append(ranges, rh)
		mu.Unlock()
		if rh == "" {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload[:partial])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			if stalled.CompareAndSwap(false, true) {
				<-r.Context().Done()
				return
			}
			return
		}
		var start int
		if _, err := fmt.Sscanf(rh, "bytes=%d-", &start); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(payload)-1, len(payload)))
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)-start))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[start:])
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "stall.bin")
	err := New(1).Download(context.Background(), Task{
		URL: srv.URL, Dest: dest, Size: int64(len(payload)), SHA1: sha1Hex(payload),
	})
	if err != nil {
		t.Fatalf("卡住后应自动重连续传: %v", err)
	}
	got, _ := os.ReadFile(dest)
	if !bytes.Equal(got, payload) {
		t.Fatal("重连后内容不一致")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ranges) != 2 || ranges[0] != "" || ranges[1] != fmt.Sprintf("bytes=%d-", partial) {
		t.Fatalf("请求 Range = %v", ranges)
	}
}

func TestDownloadSequentialBoundedRetriesKeepsPart(t *testing.T) {
	payload := bytes.Repeat([]byte("x"), 256*1024)
	const partial = 32 * 1024
	origIdle, origDelay := readIdleTimeout, reconnectDelay
	readIdleTimeout = 50 * time.Millisecond
	reconnectDelay = 0
	defer func() { readIdleTimeout, reconnectDelay = origIdle, origDelay }()

	var requests atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		start := 0
		rh := r.Header.Get("Range")
		if rh != "" {
			if _, err := fmt.Sscanf(rh, "bytes=%d-", &start); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(payload)-1, len(payload)))
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)-start))
			w.WriteHeader(http.StatusPartialContent)
		} else {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
		}
		_, _ = w.Write(payload[start : start+partial])
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "bounded.bin")
	err := New(1).Download(context.Background(), Task{URL: srv.URL, Dest: dest, Size: int64(len(payload))})
	if err == nil {
		t.Fatal("持续卡住应在有限次数后失败")
	}
	if got := requests.Load(); got != maxSourceAttempts {
		t.Fatalf("请求次数 = %d，期望 %d", got, maxSourceAttempts)
	}
	info, statErr := os.Stat(dest + ".part")
	if statErr != nil {
		t.Fatalf("失败后应保留 .part: %v", statErr)
	}
	if info.Size() != maxSourceAttempts*partial {
		t.Fatalf(".part 大小 = %d，期望 %d", info.Size(), maxSourceAttempts*partial)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("失败不应留下正式文件")
	}
}

func TestDownloadChecksumFailureDiscardsPartAndRedownloads(t *testing.T) {
	good := []byte("good-content-1234")
	bad := []byte("bad!-content-5678")
	if len(good) != len(bad) {
		t.Fatal("测试数据长度需一致")
	}
	origDelay := reconnectDelay
	reconnectDelay = 0
	defer func() { reconnectDelay = origDelay }()

	var mu sync.Mutex
	var ranges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n := len(ranges)
		ranges = append(ranges, r.Header.Get("Range"))
		mu.Unlock()
		if n == 0 {
			_, _ = w.Write(bad)
			return
		}
		_, _ = w.Write(good)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "checksum.bin")
	err := New(1).Download(context.Background(), Task{
		URL: srv.URL, Dest: dest, Size: int64(len(good)), SHA1: sha1Hex(good),
	})
	if err != nil {
		t.Fatalf("校验失败后应丢弃重下成功: %v", err)
	}
	got, _ := os.ReadFile(dest)
	if !bytes.Equal(got, good) {
		t.Fatalf("内容 = %q", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ranges) != 2 || ranges[0] != "" || ranges[1] != "" {
		t.Fatalf("校验失败后应从零重下，Range = %v", ranges)
	}
}

func TestDownloadLargeCancelKeepsPartAndResumes(t *testing.T) {
	payload := make([]byte, 5*1024*1024)
	for i := range payload {
		payload[i] = byte((i*29 + i/251) % 251)
	}
	h := sha1.Sum(payload)
	sum := hex.EncodeToString(h[:])
	const partial = 128 * 1024

	var phase atomic.Int32
	phase.Store(1)
	var mu sync.Mutex
	var ranges []string
	served := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var start, end int
		if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &start, &end); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if end >= len(payload) {
			end = len(payload) - 1
		}
		if phase.Load() == 2 {
			mu.Lock()
			ranges = append(ranges, fmt.Sprintf("%d-%d", start, end))
			mu.Unlock()
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
		w.Header().Set("Content-Length", strconv.Itoa(end-start+1))
		w.WriteHeader(http.StatusPartialContent)
		if phase.Load() == 1 && start == 0 {
			_, _ = w.Write(payload[:partial])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			close(served)
			<-r.Context().Done()
			return
		}
		_, _ = w.Write(payload[start : end+1])
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "large-cancel.bin")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- New(2).Download(ctx, Task{
			URL: srv.URL, Dest: dest, Size: int64(len(payload)), SHA1: sum,
		})
	}()
	select {
	case <-served:
	case <-time.After(3 * time.Second):
		cancel()
		t.Fatalf("未收到首段进度: %v", <-done)
	}
	time.Sleep(100 * time.Millisecond)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("取消应返回 context.Canceled，got %v", err)
	}
	if _, err := os.Stat(dest + ".part"); err != nil {
		t.Fatalf("取消后应保留 .part: %v", err)
	}
	if _, err := os.Stat(dest + ".part.state"); err != nil {
		t.Fatalf("取消后应保留分段状态: %v", err)
	}

	phase.Store(2)
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	err := New(2).Download(ctx2, Task{URL: srv.URL, Dest: dest, Size: int64(len(payload)), SHA1: sum})
	if err != nil {
		t.Fatalf("续传失败: %v", err)
	}
	got, _ := os.ReadFile(dest)
	if !bytes.Equal(got, payload) {
		t.Fatal("续传内容不一致")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ranges) == 0 {
		t.Fatal("续传应发起 Range 请求")
	}
	for _, rg := range ranges {
		if strings.HasPrefix(rg, "0-") {
			t.Fatalf("续传不应从 0 重下，ranges=%v", ranges)
		}
	}
}
