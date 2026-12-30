//go:build darwin

package platform

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"golang.org/x/sys/unix"
)

// SetProcessPriority 用 setpriority 调整游戏进程 nice 值；提升优先级可能需要额外权限。
func (darwinOS) SetProcessPriority(ctx context.Context, pid int, level string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if pid <= 0 {
		return fmt.Errorf("platform: PID 非法: %d", pid)
	}
	nice := 0
	switch level {
	case "", "normal":
		nice = 0
	case "belowNormal":
		nice = 10
	case "aboveNormal":
		nice = -5
	case "high":
		nice = -10
	case "realtime":
		nice = -20
	default:
		return fmt.Errorf("platform: 未知进程优先级 %q", level)
	}
	if err := unix.Setpriority(unix.PRIO_PROCESS, pid, nice); err != nil {
		return fmt.Errorf("platform: 设置进程 %d 优先级 %s(%d) 失败: %w", pid, level, nice, err)
	}
	return nil
}

// RenameWindow 通过 System Events 重命名指定进程的窗口标题；需要辅助功能授权。
func (darwinOS) RenameWindow(ctx context.Context, pid int, title string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if pid <= 0 {
		return fmt.Errorf("platform: PID 非法: %d", pid)
	}
	safe := strings.ReplaceAll(title, "\\", "\\\\")
	safe = strings.ReplaceAll(safe, "\"", "\\\"")
	script := fmt.Sprintf("tell application \"System Events\" to set name of every window of (first application process whose unix id is %d) to \"%s\"", pid, safe)
	out, err := exec.CommandContext(ctx, "osascript", "-e", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("platform: 重命名游戏窗口失败: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
