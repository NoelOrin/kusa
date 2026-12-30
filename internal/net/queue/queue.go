// Package queue 负责下载任务注册、进度聚合、失败计数与取消。
//
// 不 import net，由调用方传入任务与进度回调，避免循环依赖。
// 进度回调由本包串行发出，调用方无需加锁。
package queue

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

const (
	speedWindow = 250 * time.Millisecond
	emitGap     = 200 * time.Millisecond
)

// Progress 是任务队列的只读进度快照。
type Progress struct {
	Done, Total           int
	BytesDone, BytesTotal int64
	Speed                 int64 // 字节/秒，滑动窗口
	ActiveConnections     int   // 当前执行中的任务数
}

// Task 是注册到队列的单个下载任务。
type Task struct {
	// Dest 是任务唯一标识（落盘路径）。
	Dest string
	// Size 是期望字节数；<= 0 表示未知。
	Size int64
	// Execute 执行下载，report 由产生方串行调用以上报增量字节。
	Execute func(ctx context.Context, report func(int64)) error
}

// Manager 聚合一组下载任务的进度与取消状态。
type Manager struct {
	sem chan struct{}

	mu          sync.Mutex
	cancel      context.CancelFunc
	taskCancels map[string]context.CancelFunc
	emitMu      sync.Mutex

	done, total   atomic.Int64
	bytesDone     atomic.Int64
	bytesTotal    atomic.Int64
	active        atomic.Int64
	failures      atomic.Int64
	speedBytes    atomic.Int64
	speed         atomic.Int64
	speedMu       sync.Mutex
	speedSnapshot time.Time
	lastEmit      atomic.Int64
}

// NewManager 构造并发上限为 concurrency 的队列管理器。
func NewManager(concurrency int) *Manager {
	if concurrency < 1 {
		concurrency = 1
	}
	return &Manager{
		sem:           make(chan struct{}, concurrency),
		speedSnapshot: time.Now(),
	}
}

// Run 并发执行任务并串行发出进度快照；任务失败会计数并继续其余任务，上下文取消立即停止。
func (m *Manager) Run(ctx context.Context, tasks []Task, emit func(Progress)) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	taskCtxs := make([]context.Context, len(tasks))
	taskCancelsList := make([]context.CancelFunc, len(tasks))
	m.mu.Lock()
	m.cancel = cancel
	m.taskCancels = make(map[string]context.CancelFunc, len(tasks))
	for i, task := range tasks {
		taskCtx, taskCancel := context.WithCancel(runCtx)
		taskCtxs[i] = taskCtx
		taskCancelsList[i] = taskCancel
		m.taskCancels[task.Dest] = taskCancel
	}
	m.mu.Unlock()
	defer func() {
		for _, taskCancel := range taskCancelsList {
			taskCancel()
		}
		m.mu.Lock()
		m.taskCancels = nil
		m.mu.Unlock()
	}()

	m.done.Store(0)
	m.bytesDone.Store(0)
	m.failures.Store(0)
	m.speed.Store(0)
	m.speedBytes.Store(0)
	m.total.Store(int64(len(tasks)))
	var totalBytes int64
	for _, task := range tasks {
		if task.Size > 0 {
			totalBytes += task.Size
		}
	}
	m.bytesTotal.Store(totalBytes)
	m.emit(emit, true)

	var wg sync.WaitGroup
	var errMu sync.Mutex
	var errs []error
	for i, task := range tasks {
		wg.Add(1)
		go func(i int, task Task) {
			defer wg.Done()
			taskCtx := taskCtxs[i]
			defer func() {
				m.mu.Lock()
				if m.taskCancels != nil {
					delete(m.taskCancels, task.Dest)
				}
				m.mu.Unlock()
			}()
			select {
			case m.sem <- struct{}{}:
			case <-runCtx.Done():
				return
			case <-taskCtx.Done():
				if runCtx.Err() == nil {
					errMu.Lock()
					errs = append(errs, fmt.Errorf("queue: 任务 %s 已取消: %w", task.Dest, context.Canceled))
					errMu.Unlock()
				}
				return
			}
			defer func() { <-m.sem }()
			if runCtx.Err() != nil {
				return
			}
			if taskCtx.Err() != nil {
				errMu.Lock()
				errs = append(errs, fmt.Errorf("queue: 任务 %s 已取消: %w", task.Dest, context.Canceled))
				errMu.Unlock()
				return
			}
			m.active.Add(1)
			defer m.active.Add(-1)

			report := func(delta int64) {
				if delta <= 0 {
					return
				}
				m.bytesDone.Add(delta)
				m.speedBytes.Add(delta)
				m.emit(emit, false)
			}
			err := task.Execute(taskCtx, report)
			if err != nil {
				if runCtx.Err() != nil {
					return
				}
				if taskCtx.Err() != nil {
					errMu.Lock()
					errs = append(errs, fmt.Errorf("queue: 任务 %s 已取消: %w", task.Dest, context.Canceled))
					errMu.Unlock()
					m.emit(emit, true)
					return
				}
				m.failures.Add(1)
				errMu.Lock()
				errs = append(errs, fmt.Errorf("queue: 任务 %s 失败: %w", task.Dest, err))
				errMu.Unlock()
				m.emit(emit, true)
				return
			}
			m.done.Add(1)
			m.emit(emit, true)
		}(i, task)
	}
	wg.Wait()

	m.speed.Store(0)
	m.emit(emit, true)
	if runCtx.Err() != nil {
		return fmt.Errorf("queue: 队列已取消: %w", runCtx.Err())
	}
	return errors.Join(errs...)
}

// Cancel 取消当前运行中的队列。
func (m *Manager) Cancel() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil {
		m.cancel()
	}
}

// CancelTask 只取消指定落盘路径对应的任务，其余任务继续执行。
func (m *Manager) CancelTask(dest string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	cancel, ok := m.taskCancels[dest]
	if !ok {
		return false
	}
	cancel()
	return true
}

// Snapshot 返回当前聚合进度快照。
func (m *Manager) Snapshot() Progress {
	return Progress{
		Done:              int(m.done.Load()),
		Total:             int(m.total.Load()),
		BytesDone:         m.bytesDone.Load(),
		BytesTotal:        m.bytesTotal.Load(),
		Speed:             m.updateSpeed(),
		ActiveConnections: int(m.active.Load()),
	}
}

// Failures 返回失败任务数。
func (m *Manager) Failures() int {
	return int(m.failures.Load())
}

func (m *Manager) updateSpeed() int64 {
	m.speedMu.Lock()
	defer m.speedMu.Unlock()
	now := time.Now()
	elapsed := now.Sub(m.speedSnapshot)
	if elapsed >= speedWindow {
		bytes := m.speedBytes.Swap(0)
		m.speed.Store(int64(float64(bytes) / elapsed.Seconds()))
		m.speedSnapshot = now
	}
	return m.speed.Load()
}

func (m *Manager) emit(emit func(Progress), force bool) {
	if emit == nil {
		return
	}
	if !force {
		now := time.Now().UnixNano()
		last := m.lastEmit.Load()
		if now-last < int64(emitGap) {
			return
		}
		if !m.lastEmit.CompareAndSwap(last, now) {
			return
		}
	} else {
		m.lastEmit.Store(time.Now().UnixNano())
	}
	p := m.Snapshot()
	m.emitMu.Lock()
	defer m.emitMu.Unlock()
	emit(p)
}
