package app

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/NoelOrin/kusa/internal/ui"
)

// taskTracker 记录后台任务列表，供任务/速度页展示；只在 app 内写，UI 每帧读取快照。
type taskTracker struct {
	mu      sync.Mutex
	nextID  int64
	tasks   []ui.TaskView
	cancels map[int64]context.CancelFunc
	retries map[int64]func(context.Context) error
}

func newTaskTracker() *taskTracker {
	return &taskTracker{
		tasks:   make([]ui.TaskView, 0, 16),
		cancels: make(map[int64]context.CancelFunc),
		retries: make(map[int64]func(context.Context) error),
	}
}

// Begin 新建一个运行中的任务并返回 ID；cancel 与 retry 分别供取消和重试使用。
func (t *taskTracker) Begin(name, kind string, cancel context.CancelFunc, retry func(context.Context) error) int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.nextID++
	id := t.nextID
	t.tasks = append(t.tasks, ui.TaskView{
		ID: id, Name: name, Kind: kind, Status: "running", Step: "准备中",
	})
	if cancel != nil {
		t.cancels[id] = cancel
	}
	if retry != nil {
		t.retries[id] = retry
	}
	if len(t.tasks) > 60 {
		for _, old := range t.tasks[:len(t.tasks)-60] {
			delete(t.cancels, old.ID)
			delete(t.retries, old.ID)
		}
		t.tasks = append([]ui.TaskView(nil), t.tasks[len(t.tasks)-60:]...)
	}
	return id
}

// Update 更新任务进度。
func (t *taskTracker) Update(id int64, step string, done, total int64, speed float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := range t.tasks {
		if t.tasks[i].ID == id {
			if step != "" {
				t.tasks[i].Step = step
			}
			t.tasks[i].Done = done
			t.tasks[i].Total = total
			t.tasks[i].SpeedBPS = speed
			return
		}
	}
}

// Finish 把任务标记为完成、失败或已取消，并释放取消句柄。
func (t *taskTracker) Finish(id int64, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := range t.tasks {
		if t.tasks[i].ID == id {
			if cancel, ok := t.cancels[id]; ok {
				cancel()
				delete(t.cancels, id)
			}
			switch {
			case errors.Is(err, context.Canceled):
				t.tasks[i].Status = "canceled"
				t.tasks[i].Err = err.Error()
			case err != nil:
				t.tasks[i].Status = "failed"
				t.tasks[i].Err = err.Error()
			default:
				t.tasks[i].Status = "done"
				delete(t.retries, id)
				if t.tasks[i].Total > 0 {
					t.tasks[i].Done = t.tasks[i].Total
				}
			}
			return
		}
	}
}

// snapshot 返回任务副本与运行中数量。
func (t *taskTracker) snapshot() ([]ui.TaskView, int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := append([]ui.TaskView(nil), t.tasks...)
	active := 0
	for i, task := range out {
		if task.Status == "running" {
			active++
			if _, ok := t.cancels[task.ID]; ok {
				out[i].CanCancel = true
			}
		}
		if task.Status == "failed" || task.Status == "canceled" {
			if _, ok := t.retries[task.ID]; ok {
				out[i].CanRetry = true
			}
		}
	}
	return out, active
}

// Cancel 取消指定任务并返回是否存在可取消的句柄。
func (t *taskTracker) Cancel(id int64) bool {
	t.mu.Lock()
	cancel, ok := t.cancels[id]
	if ok {
		delete(t.cancels, id)
	}
	t.mu.Unlock()
	if !ok {
		return false
	}
	cancel()
	return true
}

// Retry 取出失败或已取消任务的重试闭包；取走后该任务不再可重试，避免重复触发。
func (t *taskTracker) Retry(id int64) (func(context.Context) error, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := range t.tasks {
		if t.tasks[i].ID != id {
			continue
		}
		if t.tasks[i].Status != "failed" && t.tasks[i].Status != "canceled" {
			return nil, false
		}
		retry, ok := t.retries[id]
		if ok {
			delete(t.retries, id)
		}
		return retry, ok
	}
	return nil, false
}

// beginTask 是 app 内登记任务的入口，返回任务 ID 与可取消的上下文。
func (a *App) beginTask(ctx context.Context, name, kind string, retry func(context.Context) error) (int64, context.Context) {
	if a.tasks == nil {
		a.tasks = newTaskTracker()
	}
	parent := a.baseCtx
	if parent == nil || (ctx != nil && ctx.Done() != nil) {
		parent = ctx
	}
	if parent == nil {
		parent = context.Background()
	}
	taskCtx, cancel := context.WithCancel(parent)
	return a.tasks.Begin(name, kind, cancel, retry), taskCtx
}

// cmdSnapshotTasks 返回任务与下载速度快照。
func (a *App) cmdSnapshotTasks() ui.TaskSnapshotView {
	if a.tasks == nil {
		return ui.TaskSnapshotView{}
	}
	tasks, active := a.tasks.snapshot()
	snap := ui.TaskSnapshotView{Tasks: tasks, Active: active}
	if a.downloader != nil {
		snap.SpeedBPS = a.downloader.Speed()
		snap.ActiveConnections = a.downloader.ActiveConnections()
	}
	return snap
}

// cmdCancelTask 取消指定后台任务。
func (a *App) cmdCancelTask(_ context.Context, id int64) error {
	if a.tasks == nil || !a.tasks.Cancel(id) {
		return fmt.Errorf("app: 任务 %d 当前无法取消", id)
	}
	return nil
}

// cmdRetryTask 重试指定失败或已取消的后台任务。
func (a *App) cmdRetryTask(ctx context.Context, id int64) error {
	if a.tasks == nil {
		return fmt.Errorf("app: 任务 %d 当前无法重试", id)
	}
	retry, ok := a.tasks.Retry(id)
	if !ok {
		return fmt.Errorf("app: 任务 %d 当前无法重试", id)
	}
	return retry(ctx)
}

// cmdSearchComp 检索资源项目。
