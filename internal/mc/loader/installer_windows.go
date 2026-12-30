//go:build windows

package loader

import (
	"os/exec"
	"strconv"
)

// configureProcess 在 Windows 上无需额外进程组配置。
func configureProcess(cmd *exec.Cmd) {}

// killProcess 杀掉安装器子进程及其子孙进程。
func killProcess(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	if err := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run(); err == nil {
		return nil
	}
	return cmd.Process.Kill()
}
