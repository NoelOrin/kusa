package queue

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRunAggregatesProgress(t *testing.T) {
	m := NewManager(2)
	var tasks []Task
	for i := range 3 {
		tasks = append(tasks, Task{
			Dest: "/tmp/" + string(rune('a'+i)),
			Size: 100,
			Execute: func(_ context.Context, report func(int64)) error {
				report(40)
				report(60)
				return nil
			},
		})
	}
	var last Progress
	var emits int
	if err := m.Run(context.Background(), tasks, func(p Progress) {
		emits++
		last = p
	}); err != nil {
		t.Fatal(err)
	}
	snap := m.Snapshot()
	if snap.Done != 3 || snap.Total != 3 || snap.BytesDone != 300 || snap.BytesTotal != 300 {
		t.Fatalf("Snapshot = %+v", snap)
	}
	if last.Done != 3 || last.BytesDone != 300 {
		t.Fatalf("最后一次 emit = %+v", last)
	}
	if emits < 3 {
		t.Fatalf("emit 次数 = %d", emits)
	}
}

func TestRunRespectsConcurrency(t *testing.T) {
	m := NewManager(2)
	var active, peak atomic.Int64
	var tasks []Task
	for i := range 5 {
		tasks = append(tasks, Task{
			Dest: "/tmp/f" + string(rune('0'+i)),
			Execute: func(_ context.Context, _ func(int64)) error {
				cur := active.Add(1)
				for {
					p := peak.Load()
					if cur <= p || peak.CompareAndSwap(p, cur) {
						break
					}
				}
				time.Sleep(10 * time.Millisecond)
				active.Add(-1)
				return nil
			},
		})
	}
	if err := m.Run(context.Background(), tasks, nil); err != nil {
		t.Fatal(err)
	}
	if peak.Load() > 2 {
		t.Fatalf("峰值并发 = %d, 上限 2", peak.Load())
	}
}

func TestCancelStopsRemainingTasks(t *testing.T) {
	m := NewManager(1)
	started := make(chan struct{})
	canceled := make(chan struct{})
	var once sync.Once
	var ran atomic.Int64
	execute := func(_ context.Context, _ func(int64)) error {
		ran.Add(1)
		once.Do(func() { close(started) })
		<-canceled
		return nil
	}
	tasks := []Task{
		{Dest: "/tmp/first", Execute: execute},
		{Dest: "/tmp/second", Execute: execute},
	}
	go func() {
		<-started
		m.Cancel()
		close(canceled)
	}()
	err := m.Run(context.Background(), tasks, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run = %v, want context.Canceled", err)
	}
	if ran.Load() != 1 {
		t.Fatalf("取消后仍执行了 %d 个任务", ran.Load())
	}
}
func TestFailuresCounted(t *testing.T) {
	m := NewManager(2)
	wantErr := errors.New("boom")
	tasks := []Task{
		{Dest: "/tmp/ok", Size: 10, Execute: func(_ context.Context, report func(int64)) error {
			report(10)
			return nil
		}},
		{Dest: "/tmp/bad", Size: 10, Execute: func(_ context.Context, _ func(int64)) error {
			return wantErr
		}},
	}
	err := m.Run(context.Background(), tasks, nil)
	if !errors.Is(err, wantErr) {
		t.Fatalf("Run = %v, want boom", err)
	}
	if m.Failures() != 1 {
		t.Fatalf("Failures = %d, want 1", m.Failures())
	}
	if snap := m.Snapshot(); snap.Done != 1 || snap.BytesDone != 10 {
		t.Fatalf("Snapshot = %+v", snap)
	}
}

func TestSpeedSnapshot(t *testing.T) {
	m := NewManager(1)
	go func() {
		_ = m.Run(context.Background(), []Task{{
			Dest: "/tmp/speed",
			Execute: func(_ context.Context, report func(int64)) error {
				report(64 * 1024)
				time.Sleep(350 * time.Millisecond)
				return nil
			},
		}}, nil)
	}()
	time.Sleep(300 * time.Millisecond)
	if got := m.Snapshot().Speed; got <= 0 {
		t.Fatalf("Speed = %d, want > 0", got)
	}
}

func TestEmitSerialized(t *testing.T) {
	m := NewManager(4)
	var mu sync.Mutex
	var active, peak int
	var tasks []Task
	for i := range 4 {
		tasks = append(tasks, Task{
			Dest: "/tmp/e" + string(rune('0'+i)),
			Size: 100,
			Execute: func(_ context.Context, report func(int64)) error {
				for range 5 {
					report(20)
				}
				return nil
			},
		})
	}
	if err := m.Run(context.Background(), tasks, func(Progress) {
		mu.Lock()
		active++
		if active > peak {
			peak = active
		}
		time.Sleep(time.Millisecond)
		active--
		mu.Unlock()
	}); err != nil {
		t.Fatal(err)
	}
	if peak != 1 {
		t.Fatalf("进度回调应串行，峰值并发 = %d", peak)
	}
}

func TestCancelTaskCancelsOnlyTarget(t *testing.T) {
	m := NewManager(1)
	started := make(chan struct{})
	var ranSecond atomic.Bool
	tasks := []Task{
		{Dest: "/tmp/first", Execute: func(ctx context.Context, _ func(int64)) error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		}},
		{Dest: "/tmp/second", Execute: func(_ context.Context, _ func(int64)) error {
			ranSecond.Store(true)
			return nil
		}},
	}
	errCh := make(chan error, 1)
	go func() { errCh <- m.Run(context.Background(), tasks, nil) }()
	<-started
	if m.CancelTask("/tmp/unknown") {
		t.Fatal("未知任务不应返回可取消")
	}
	if !m.CancelTask("/tmp/first") {
		t.Fatal("应能取消运行中的目标任务")
	}
	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run = %v，应包含 context.Canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("取消后 Run 未返回")
	}
	if !ranSecond.Load() {
		t.Fatal("取消单任务不应阻止其余任务执行")
	}
	if m.CancelTask("/tmp/first") {
		t.Fatal("已完成的任务不应仍可取消")
	}
}

func TestCancelTaskCancelsPendingTask(t *testing.T) {
	m := NewManager(1)
	started := make(chan string, 1)
	release := make(chan struct{})
	var runs atomic.Int64
	execute := func(dest string) func(context.Context, func(int64)) error {
		return func(_ context.Context, _ func(int64)) error {
			runs.Add(1)
			started <- dest
			<-release
			return nil
		}
	}
	tasks := []Task{
		{Dest: "/tmp/first", Execute: execute("/tmp/first")},
		{Dest: "/tmp/second", Execute: execute("/tmp/second")},
	}
	errCh := make(chan error, 1)
	go func() { errCh <- m.Run(context.Background(), tasks, nil) }()
	first := <-started
	pending := "/tmp/first"
	if first == pending {
		pending = "/tmp/second"
	}
	if !m.CancelTask(pending) {
		t.Fatal("应能取消排队中的任务")
	}
	close(release)
	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run = %v，应包含 context.Canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run 未返回")
	}
	if runs.Load() != 1 {
		t.Fatal("已取消的排队任务不应执行")
	}
}
