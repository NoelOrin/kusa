package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/NoelOrin/kusa/internal/config"
)

// cmdExportSettings 把当前配置（不含 secrets 与代理密码）导出为 JSON 文件。
func (a *App) cmdExportSettings(ctx context.Context, dest string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("app: 导出设置已取消: %w", err)
	}
	if strings.TrimSpace(dest) == "" {
		return fmt.Errorf("app: 配置导出路径不能为空")
	}
	data, err := json.MarshalIndent(a.configSnapshot(), "", "  ")
	if err != nil {
		return fmt.Errorf("app: 序列化设置失败: %w", err)
	}
	if err := os.WriteFile(dest, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("app: 写入设置文件失败: %w", err)
	}
	return nil
}

// cmdImportSettings 读取并校验配置文件：先备份当前配置，再经 SetConfig 落盘与应用。
func (a *App) cmdImportSettings(ctx context.Context, src string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("app: 导入设置已取消: %w", err)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("app: 读取设置文件失败: %w", err)
	}
	cfg, err := config.Parse(data)
	if err != nil {
		return err
	}
	currentPath := filepath.Join(a.DataDir, config.FileName)
	if old, rerr := os.ReadFile(currentPath); rerr == nil {
		_ = os.WriteFile(currentPath+".bak", old, 0o600)
	}
	return a.SetConfig(ctx, cfg)
}
