package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/NoelOrin/kusa/internal/platform"
)

// cmdSelectFolder 弹出系统文件夹选择框；取消时返回空字符串与 nil。
func (a *App) cmdSelectFolder(ctx context.Context) (string, error) {
	dir, err := a.Platform.OpenDir(ctx, platform.FileDialogSpec{Title: "kusa"})
	if errors.Is(err, platform.ErrDialogCanceled) {
		return "", nil
	}
	return dir, err
}

// cmdAddInstanceRoot 登记一个包含实例子目录的文件夹并刷新实例列表。
func (a *App) cmdAddInstanceRoot(ctx context.Context, dir string) error {
	if a.instances == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return fmt.Errorf("app: 实例文件夹不能为空")
	}
	if err := a.instances.AddRoot(dir); err != nil {
		return err
	}
	a.refreshInstances(ctx)
	return nil
}

// cmdInstanceRoots 返回默认与额外登记的全部实例文件夹。
func (a *App) cmdInstanceRoots() []string {
	if a.instances == nil {
		return []string{a.InstancesDir}
	}
	roots, err := a.instances.Roots()
	if err != nil {
		if a.Log != nil {
			a.Log.Warn("读取实例文件夹失败", "err", err)
		}
		return []string{a.InstancesDir}
	}
	return roots
}
