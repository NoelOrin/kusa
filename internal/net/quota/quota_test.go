package quota

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAcquireEnforcesGlobalLimit(t *testing.T) {
	lim := NewLimiter(2, 2, 0)
	var active, peak atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			release, err := lim.Acquire(context.Background(), "a.example")
			if err != nil {
				t.Error(err)
				return
			}
			defer release()
			cur := active.Add(1)
			for {
				p := peak.Load()
				if cur <= p || peak.CompareAndSwap(p, cur) {
					break
				}
			}
			time.Sleep(15 * time.Millisecond)
			active.Add(-1)
		}()
	}
	wg.Wait()
	if peak.Load() > 2 {
		t.Fatalf("峰值并发 = %d, 上限 2", peak.Load())
	}
	if lim.ActiveConnections() != 0 {
		t.Fatalf("释放后活跃连接 = %d", lim.ActiveConnections())
	}
}

func TestPerHostLimitIndependent(t *testing.T) {
	lim := NewLimiter(10, 1, 0)
	r1, err := lim.Acquire(context.Background(), "a.example")
	if err != nil {
		t.Fatal(err)
	}
	defer r1()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := lim.Acquire(ctx, "a.example"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("同主机应被限额阻塞，err = %v", err)
	}

	r2, err := lim.Acquire(context.Background(), "b.example")
	if err != nil {
		t.Fatalf("不同主机应可获取连接: %v", err)
	}
	r2()
}

func TestAcquireCancelReleasesSlot(t *testing.T) {
	lim := NewLimiter(1, 1, 0)
	r, err := lim.Acquire(context.Background(), "a.example")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := lim.Acquire(ctx, "a.example")
		done <- err
	}()
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("取消应返回 context.Canceled，got %v", err)
	}
	r()
	// 释放后立刻能再获取，说明等待者未占用配额。
	r2, err := lim.Acquire(context.Background(), "a.example")
	if err != nil {
		t.Fatal(err)
	}
	r2()
}

func TestThrottleLimitsBandwidth(t *testing.T) {
	const limitKBps = 64
	lim := NewLimiter(4, 4, limitKBps)
	start := time.Now()
	for i := 0; i < 6; i++ {
		if err := lim.Throttle(context.Background(), 32*1024); err != nil {
			t.Fatal(err)
		}
	}
	elapsed := time.Since(start)
	// 192 KiB 减去 128 KiB 突发额度后应至少等待约 1 秒。
	if elapsed < 800*time.Millisecond {
		t.Fatalf("限速未生效，耗时 %v", elapsed)
	}
}

func TestThrottleCancel(t *testing.T) {
	lim := NewLimiter(4, 4, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := lim.Throttle(ctx, 1024*1024); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("节流应响应取消，got %v", err)
	}
}

func TestSpeedSnapshot(t *testing.T) {
	lim := NewLimiter(4, 4, 0)
	lim.Record(100 * 1024)
	time.Sleep(300 * time.Millisecond)
	if got := lim.Speed(); got <= 0 {
		t.Fatalf("Speed() = %d, want > 0", got)
	}
}
