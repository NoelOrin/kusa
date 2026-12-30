//go:build windows

package platform

import (
	"context"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winShell32        = windows.NewLazySystemDLL("user32.dll")
	winProcEnumWindow = winShell32.NewProc("EnumWindows")
	winProcGetWindow  = winShell32.NewProc("GetWindowThreadProcessId")
	winProcIsVisible  = winShell32.NewProc("IsWindowVisible")
	winProcSetText    = winShell32.NewProc("SetWindowTextW")
)

// SetProcessPriority 用 SetPriorityClass 调整游戏进程优先级。
func (windowsOS) SetProcessPriority(ctx context.Context, pid int, level string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if pid <= 0 {
		return fmt.Errorf("platform: PID 非法: %d", pid)
	}
	var class uint32
	switch level {
	case "", "normal":
		return nil
	case "belowNormal":
		class = windows.BELOW_NORMAL_PRIORITY_CLASS
	case "aboveNormal":
		class = windows.ABOVE_NORMAL_PRIORITY_CLASS
	case "high":
		class = windows.HIGH_PRIORITY_CLASS
	case "realtime":
		class = windows.REALTIME_PRIORITY_CLASS
	default:
		return fmt.Errorf("platform: 未知进程优先级 %q", level)
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_INFORMATION, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("platform: 打开进程 %d 失败: %w", pid, err)
	}
	defer windows.CloseHandle(h)
	if err := windows.SetPriorityClass(h, class); err != nil {
		return fmt.Errorf("platform: 设置进程 %d 优先级失败: %w", pid, err)
	}
	return nil
}

// RenameWindow 枚举顶层窗口并调用 SetWindowTextW 重命名指定 PID 的游戏窗口。
func (windowsOS) RenameWindow(ctx context.Context, pid int, title string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if pid <= 0 {
		return fmt.Errorf("platform: PID 非法: %d", pid)
	}
	titlePtr, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return fmt.Errorf("platform: 窗口标题非法: %w", err)
	}
	target := uint32(pid)
	found := false
	var setErr error
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		var wpid uint32
		winProcGetWindow.Call(hwnd, uintptr(unsafe.Pointer(&wpid)))
		if wpid != target {
			return 1
		}
		if visible, _, _ := winProcIsVisible.Call(hwnd); visible == 0 {
			return 1
		}
		if r, _, e := winProcSetText.Call(hwnd, uintptr(unsafe.Pointer(titlePtr))); r != 0 {
			found = true
		} else if e != nil {
			setErr = e
		}
		return 1
	})
	if r, _, e := winProcEnumWindow.Call(cb, 0); r == 0 {
		return fmt.Errorf("platform: 枚举窗口失败: %v", e)
	}
	if !found {
		if setErr != nil {
			return fmt.Errorf("platform: 重命名游戏窗口失败: %v", setErr)
		}
		return fmt.Errorf("platform: 未找到 PID %d 的可见窗口", pid)
	}
	return nil
}
