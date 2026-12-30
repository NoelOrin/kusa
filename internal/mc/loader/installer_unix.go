//go:build unix

package loader

import (
	"os/exec"
	"syscall"
)

// configureProcess 让安装器在独立进程组中运行，便于取消时杀掉整棵进程树。
func configureProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcess 杀掉安装器所在进程组。
func killProcess(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
		return cmd.Process.Kill()
	}
	return nil
}
