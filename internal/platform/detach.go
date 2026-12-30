package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// detach 启动一个与 kusa 脱离的进程：不继承 stdio，父进程退出也不影响它。
//
// 游戏进程必须脱离：kusa 关闭后游戏要继续跑，直连终端也会污染启动器的输出。
func detach(_ context.Context, spec ProcessSpec) error {
	_, err := startDetachedProcess(spec)
	return err
}

// startDetachedProcess 启动脱离子进程并返回 PID；PID 用于记录运行态与停止。
func startDetachedProcess(spec ProcessSpec) (int, error) {
	if spec.Path == "" {
		return 0, fmt.Errorf("platform: 启动进程缺少可执行路径")
	}

	cmd := exec.Command(spec.Path, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = append(os.Environ(), spec.Env...)
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.Stdin = nil
	cmd.SysProcAttr = winDetachSysProcAttr(spec.HideWindow)

	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("platform: 启动 %s 失败: %w", spec.Path, err)
	}

	// 子进程已启动，尽快回收，避免僵尸进程。
	go func() { _ = cmd.Wait() }()
	return cmd.Process.Pid, nil
}

// stopDetachedProcess 结束指定 PID 的脱离子进程；已不存在视为成功。
func stopDetachedProcess(ctx context.Context, pid int) error {
	if pid <= 0 {
		return fmt.Errorf("platform: 停止进程缺少有效 PID")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return fmt.Errorf("platform: 定位进程 %d: %w", pid, err)
	}
	if err := proc.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("platform: 结束进程 %d: %w", pid, err)
	}
	return nil
}
