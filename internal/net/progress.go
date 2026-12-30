package net

import (
	"sync"

	"github.com/NoelOrin/kusa/internal/net/queue"
)

// Progress 是下载进度的只读快照，由队列聚合后串行传给 Task.OnProgress。
type Progress = queue.Progress

// progressEmitter 保证 Task.OnProgress 回调严格串行，调用方无需加锁。
type progressEmitter struct {
	mu sync.Mutex
	cb func(Progress)
}

func newProgressEmitter(cb func(Progress)) *progressEmitter {
	return &progressEmitter{cb: cb}
}

func (e *progressEmitter) Emit(p Progress) {
	if e == nil || e.cb == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.cb(p)
}
