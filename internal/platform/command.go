package platform

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// guardOS 保证平台专属实现只在对应 GOOS 上执行。
func guardOS(goos string) error {
	if runtime.GOOS != goos {
		return ErrUnsupported
	}
	return nil
}

// runCommandOutput 在超时内执行外部系统命令并返回标准输出。
//
// 所有外部命令统一走此入口，避免遗漏超时与隐藏窗口。
func runCommandOutput(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, name, args...)
	cmd.SysProcAttr = winDetachSysProcAttr(true)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("platform: 执行 %s: %w: %s", name, err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// psQuote 将字符串转成 PowerShell 单引号字面量。
func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// asQuote 将字符串转成 AppleScript 双引号字面量。
func asQuote(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	return "\"" + s + "\""
}
