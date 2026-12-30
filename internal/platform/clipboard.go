package platform

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// darwinClipboardGet 用 pbpaste 读取 macOS 剪贴板。
func darwinClipboardGet(ctx context.Context) (string, error) {
	if err := guardOS("darwin"); err != nil {
		return "", err
	}
	out, err := runCommandOutput(ctx, 3*time.Second, "pbpaste")
	if err != nil {
		return "", fmt.Errorf("platform: 读取剪贴板: %w", err)
	}
	return out, nil
}

// darwinClipboardSet 用 pbcopy 写入 macOS 剪贴板。
func darwinClipboardSet(ctx context.Context, text string) error {
	if err := guardOS("darwin"); err != nil {
		return err
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, "pbcopy")
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("platform: 写入剪贴板: %w", err)
	}
	return nil
}
