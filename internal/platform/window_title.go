package platform

import "context"

// WindowTitler 是可选平台能力：按 PID 重命名游戏窗口标题。
type WindowTitler interface {
	RenameWindow(ctx context.Context, pid int, title string) error
}

// ProcessPrioritizer 是可选平台能力：调整游戏进程优先级。
type ProcessPrioritizer interface {
	SetProcessPriority(ctx context.Context, pid int, level string) error
}
