package rangedl

import (
	"bytes"
	"context"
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

	"github.com/NoelOrin/kusa/internal/net/quota"
)

func makePayload(size int) []byte {
	b := make([]byte, size)
	for i := range b {
		b[i] = byte((i*31 + i/257) % 251)
	}
	return b
}

func rangeServer(t *testing.T, payload []byte, onRange func(start, end int)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rh := r.Header.Get("Range")
		if rh == "" {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			_, _ = w.Write(payload)
			return
		}
		var start, end int
		if _, err := fmt.Sscanf(rh, "bytes=%d-%d", &start, &end); err != nil {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		if end >= len(payload) {
			end = len(payload) - 1
		}
		if start < 0 || start > end {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		if onRange != nil {
			onRange(start, end)
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
		w.Header().Set("Content-Length", strconv.Itoa(end-start+1))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[start : end+1])
	}))
}

func TestTrySegmentsAndAssembles(t *testing.T) {
	payload := makePayload(12 * 1024 * 1024)
	var requests atomic.Int64
	srv := rangeServer(t, payload, func(int, int) { requests.Add(1) })
	defer srv.Close()

	part := filepath.Join(t.TempDir(), "big.part")
	var reported atomic.Int64
	lim := quota.NewLimiter(8, 8, 0)
	ok, err := Try(context.Background(), srv.URL, part, int64(len(payload)), lim, func(n int64) {
		reported.Add(n)
	})
	if err != nil || !ok {
		t.Fatalf("Try = %v, %v", ok, err)
	}
	got, err := os.ReadFile(part)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatal("分段拼装内容不一致")
	}
	if reported.Load() != int64(len(payload)) {
		t.Fatalf("上报字节 = %d, want %d", reported.Load(), len(payload))
	}
	if requests.Load() < 2 {
		t.Fatalf("应产生多个 Range 请求，got %d", requests.Load())
	}
}

func TestTryProbesUnknownSize(t *testing.T) {
	payload := makePayload(5 * 1024 * 1024)
	srv := rangeServer(t, payload, nil)
	defer srv.Close()

	part := filepath.Join(t.TempDir(), "unknown.part")
	ok, err := Try(context.Background(), srv.URL, part, -1, quota.NewLimiter(8, 8, 0), nil)
	if err != nil || !ok {
		t.Fatalf("Try = %v, %v", ok, err)
	}
	got, _ := os.ReadFile(part)
	if !bytes.Equal(got, payload) {
		t.Fatal("探测后分段内容不一致")
	}
}

func TestTrySmallFileSkipsProbe(t *testing.T) {
	var requests atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte("tiny"))
	}))
	defer srv.Close()

	part := filepath.Join(t.TempDir(), "tiny.part")
	ok, err := Try(context.Background(), srv.URL, part, 4, quota.NewLimiter(8, 8, 0), nil)
	if ok || err != nil {
		t.Fatalf("Try = %v, %v, want false, nil", ok, err)
	}
	if requests.Load() != 0 {
		t.Fatalf("小文件不应发起 Range 探测，请求数 = %d", requests.Load())
	}
}

func TestTryFallsBackWhenRangeUnsupported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(makePayload(1024))
	}))
	defer srv.Close()

	part := filepath.Join(t.TempDir(), "no-range.part")
	ok, err := Try(context.Background(), srv.URL, part, -1, quota.NewLimiter(8, 8, 0), nil)
	if ok || err != nil {
		t.Fatalf("Try = %v, %v, want false, nil", ok, err)
	}
	if _, statErr := os.Stat(part); !os.IsNotExist(statErr) {
		t.Fatal("不支持 Range 时应清理临时文件")
	}

	ok, err = Try(context.Background(), srv.URL, part, SmallFileThreshold+1, quota.NewLimiter(8, 8, 0), nil)
	if ok || err != nil {
		t.Fatalf("已知大小不支持 Range = %v, %v, want false, nil", ok, err)
	}
}

func TestTryRetriesFailedSegment(t *testing.T) {
	payload := makePayload(5 * 1024 * 1024)
	var failures atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var start, end int
		if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &start, &end); err != nil {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload)
			return
		}
		if start > 0 && failures.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if end >= len(payload) {
			end = len(payload) - 1
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
		w.Header().Set("Content-Length", strconv.Itoa(end-start+1))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[start : end+1])
	}))
	defer srv.Close()

	origRetry := retryDelay
	retryDelay = 0
	defer func() { retryDelay = origRetry }()

	part := filepath.Join(t.TempDir(), "retry.part")
	ok, err := Try(context.Background(), srv.URL, part, int64(len(payload)), quota.NewLimiter(8, 8, 0), nil)
	if err != nil || !ok {
		t.Fatalf("单段失败应重试成功，got %v, %v", ok, err)
	}
	got, _ := os.ReadFile(part)
	if !bytes.Equal(got, payload) {
		t.Fatal("重试后内容不一致")
	}
}

func TestTryReportsIncompleteSegment(t *testing.T) {
	payload := makePayload(5 * 1024 * 1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var start, end int
		if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &start, &end); err != nil {
			_, _ = w.Write(payload)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[start : start+(end-start)/2])
	}))
	defer srv.Close()

	origRetry := retryDelay
	retryDelay = 0
	defer func() { retryDelay = origRetry }()

	part := filepath.Join(t.TempDir(), "short.part")
	ok, err := Try(context.Background(), srv.URL, part, int64(len(payload)), quota.NewLimiter(8, 8, 0), nil)
	if ok || err == nil {
		t.Fatalf("分段不完整应报错，got %v, %v", ok, err)
	}
	if _, statErr := os.Stat(part); statErr != nil {
		t.Fatal("失败时应保留临时文件以供续传")
	}
	if _, statErr := os.Stat(part + ".state"); statErr != nil {
		t.Fatal("失败时应保留分段进度状态")
	}
}

func TestTryCancelRemovesPart(t *testing.T) {
	payload := makePayload(5 * 1024 * 1024)
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var start, end int
		if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &start, &end); err != nil {
			_, _ = w.Write(payload)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[start : start+1024])
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	part := filepath.Join(t.TempDir(), "cancel.part")
	done := make(chan error, 1)
	go func() {
		_, err := Try(ctx, srv.URL, part, int64(len(payload)), quota.NewLimiter(8, 8, 0), nil)
		done <- err
	}()
	<-started
	cancel()
	err := <-done
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("取消应返回 context.Canceled, got %v", err)
	}
	if _, statErr := os.Stat(part); statErr != nil {
		t.Fatal("取消后应保留未完成 .part")
	}
}

func TestTryAdaptiveSplitOnSlowSegment(t *testing.T) {
	payload := makePayload(16 * 1024 * 1024)
	var mu sync.Mutex
	var ranges []string
	var slowOnce atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var start, end int
		if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &start, &end); err != nil {
			_, _ = w.Write(payload)
			return
		}
		mu.Lock()
		ranges = append(ranges, fmt.Sprintf("%d-%d", start, end))
		mu.Unlock()
		if start == 0 && end == 8*1024*1024-1 && slowOnce.CompareAndSwap(false, true) {
			// 首段首次请求刻意放慢，触发自适应拆分；其余请求全速。
			time.Sleep(200 * time.Millisecond)
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
		w.Header().Set("Content-Length", strconv.Itoa(end-start+1))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[start : end+1])
	}))
	defer srv.Close()

	origSlowCheck, origFast, origSplit := slowCheck, clearlyFastSegmentBytesPerSecond, slowSplitThreshold
	origRetry, origMinRestart := retryDelay, minRestartRemaining
	slowCheck = 150 * time.Millisecond
	clearlyFastSegmentBytesPerSecond = 1024
	slowSpeedBytesPerSecond = 1024
	slowSplitThreshold = 64 * 1024
	minRestartRemaining = 1024
	retryDelay = 0
	defer func() {
		slowCheck, clearlyFastSegmentBytesPerSecond, slowSplitThreshold = origSlowCheck, origFast, origSplit
		retryDelay, minRestartRemaining = origRetry, origMinRestart
	}()

	part := filepath.Join(t.TempDir(), "split.part")
	ok, err := Try(context.Background(), srv.URL, part, int64(len(payload)), quota.NewLimiter(8, 8, 0), nil)
	if err != nil || !ok {
		t.Fatalf("Try = %v, %v", ok, err)
	}
	got, err := os.ReadFile(part)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("自适应拆分后内容不一致: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ranges) <= 2 {
		t.Fatalf("应触发拆分或重试，实际请求 %d 次: %s", len(ranges), strings.Join(ranges, ","))
	}
}

func TestTryResumesFromSavedSegmentState(t *testing.T) {
	payload := makePayload(12 * 1024 * 1024)
	var phase atomic.Int32
	phase.Store(1)
	var mu sync.Mutex
	var resumedRanges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var start, end int
		if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &start, &end); err != nil {
			_, _ = w.Write(payload)
			return
		}
		if end >= len(payload) {
			end = len(payload) - 1
		}
		if phase.Load() == 1 && start > 0 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if phase.Load() == 2 {
			mu.Lock()
			resumedRanges = append(resumedRanges, fmt.Sprintf("%d-%d", start, end))
			mu.Unlock()
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
		w.Header().Set("Content-Length", strconv.Itoa(end-start+1))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[start : end+1])
	}))
	defer srv.Close()

	origRetry := retryDelay
	retryDelay = 0
	defer func() { retryDelay = origRetry }()

	part := filepath.Join(t.TempDir(), "resume.part")
	lim := quota.NewLimiter(8, 8, 0)
	if ok, err := Try(context.Background(), srv.URL, part, int64(len(payload)), lim, nil); err == nil || ok {
		t.Fatalf("首轮应失败并保留进度，got %v, %v", ok, err)
	}
	if _, err := os.Stat(part + ".state"); err != nil {
		t.Fatalf("失败后应保留分段状态: %v", err)
	}

	phase.Store(2)
	if ok, err := Try(context.Background(), srv.URL, part, int64(len(payload)), lim, nil); err != nil || !ok {
		t.Fatalf("续传应成功，got %v, %v", ok, err)
	}
	got, err := os.ReadFile(part)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("续传后内容不一致: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(resumedRanges) == 0 {
		t.Fatal("续传应发起新的 Range 请求")
	}
	for _, rg := range resumedRanges {
		var start, end int
		if _, err := fmt.Sscanf(rg, "%d-%d", &start, &end); err == nil && start == 0 {
			t.Fatalf("续传不应从 0 重下，ranges=%v", resumedRanges)
		}
	}
	if _, err := os.Stat(part + ".state"); !os.IsNotExist(err) {
		t.Fatalf("成功后应清理进度状态: %v", err)
	}
}

func TestTryStuckSegmentReconnectsFromProgress(t *testing.T) {
	payload := makePayload(5 * 1024 * 1024)
	const partial = 64 * 1024
	var stalled atomic.Bool
	var mu sync.Mutex
	var ranges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var start, end int
		if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &start, &end); err != nil {
			_, _ = w.Write(payload)
			return
		}
		if end >= len(payload) {
			end = len(payload) - 1
		}
		mu.Lock()
		ranges = append(ranges, fmt.Sprintf("%d-%d", start, end))
		mu.Unlock()
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
		w.Header().Set("Content-Length", strconv.Itoa(end-start+1))
		w.WriteHeader(http.StatusPartialContent)
		if start == 0 && stalled.CompareAndSwap(false, true) {
			_, _ = w.Write(payload[start : start+partial])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			<-r.Context().Done()
			return
		}
		_, _ = w.Write(payload[start : end+1])
	}))
	defer srv.Close()

	origTimeout, origRetry := readTimeout, retryDelay
	readTimeout = 100 * time.Millisecond
	retryDelay = 0
	defer func() { readTimeout, retryDelay = origTimeout, origRetry }()

	part := filepath.Join(t.TempDir(), "stuck.part")
	if ok, err := Try(context.Background(), srv.URL, part, int64(len(payload)), quota.NewLimiter(8, 8, 0), nil); err != nil || !ok {
		t.Fatalf("卡住后应重连成功，got %v, %v", ok, err)
	}
	got, _ := os.ReadFile(part)
	if !bytes.Equal(got, payload) {
		t.Fatal("重连后内容不一致")
	}
	mu.Lock()
	defer mu.Unlock()
	resumed := false
	for _, rg := range ranges {
		if strings.HasPrefix(rg, strconv.Itoa(partial)+"-") {
			resumed = true
		}
	}
	if !resumed {
		t.Fatalf("重连应从已写入偏移 %d 续传，ranges=%v", partial, ranges)
	}
}
