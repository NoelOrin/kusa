package loader

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// lockedBuffer 是并发安全的输出缓冲，供安装器子进程的标准输出与错误共用。
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write 追加写入输出。
func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// String 返回当前输出快照。
func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// RunInstaller 以 javaPath 执行一条安装器步骤，返回生成的版本清单 JSON。
//
// 非零退出返回包装 ErrInstallerFailed 的错误并附输出尾部；ctx 取消会立即
// 杀掉子进程；失败或取消时删除本次生成的半成品清单。
func RunInstaller(ctx context.Context, step InstallerStep, javaPath string) ([]byte, error) {
	if strings.TrimSpace(javaPath) == "" {
		return nil, fmt.Errorf("loader: 未提供 Java 路径: %w", ErrInstallerFailed)
	}
	if strings.TrimSpace(step.Jar.Dest) == "" {
		return nil, fmt.Errorf("loader: 安装器 Jar 路径为空: %w", ErrInstallerFailed)
	}
	if strings.TrimSpace(step.ExpectManifest) == "" {
		return nil, fmt.Errorf("loader: 安装器未指定预期清单路径: %w", ErrInvalidProfile)
	}

	beforeStat, beforeErr := os.Stat(step.ExpectManifest)
	args := append([]string{"-jar", step.Jar.Dest}, step.Args...)
	cmd := exec.CommandContext(ctx, javaPath, args...)
	configureProcess(cmd)
	cmd.Cancel = func() error { return killProcess(cmd) }
	cmd.WaitDelay = 2 * time.Second
	if step.WorkDir != "" {
		cmd.Dir = step.WorkDir
	}
	var output lockedBuffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	runErr := cmd.Run()

	cleanup := func() {
		after, afterErr := os.Stat(step.ExpectManifest)
		if afterErr == nil && (beforeErr != nil || after.ModTime() != beforeStat.ModTime() || after.Size() != beforeStat.Size()) {
			_ = os.Remove(step.ExpectManifest)
		}
	}

	if ctxErr := ctx.Err(); ctxErr != nil {
		cleanup()
		return nil, fmt.Errorf("loader: 安装器执行被取消: %w", ctxErr)
	}
	if runErr != nil {
		cleanup()
		tail := lastLines(output.String(), 20)
		return nil, fmt.Errorf("loader: 安装器执行失败: %w: %s", errors.Join(ErrInstallerFailed, runErr), tail)
	}

	data, err := os.ReadFile(step.ExpectManifest)
	if err != nil {
		return nil, fmt.Errorf("loader: 读取安装器生成的版本清单 %s 失败: %w", step.ExpectManifest, errors.Join(ErrInvalidProfile, err))
	}
	if _, err := validateManifest(data, ""); err != nil {
		cleanup()
		return nil, err
	}
	return data, nil
}

// lastLines 返回输出最后 count 行。
func lastLines(text string, count int) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return strings.Join(lines, "\n")
}
