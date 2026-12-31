package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/NoelOrin/kusa/internal/ui"
)

// instanceGameDir 返回实例的游戏目录。
func (a *App) instanceGameDir(name string) (string, error) {
	if a.instances == nil {
		return "", fmt.Errorf("app: 尚未启动")
	}
	layout, err := a.instances.Layout(name)
	if err != nil {
		return "", err
	}
	return layout.GameDir, nil
}

// cmdListInstanceScreenshots 列出实例 screenshots 目录下的 PNG 截图。
func (a *App) cmdListInstanceScreenshots(ctx context.Context, name string) (ui.ScreenshotListView, error) {
	gameDir, err := a.instanceGameDir(name)
	if err != nil {
		return ui.ScreenshotListView{}, err
	}
	dir := filepath.Join(gameDir, "screenshots")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return ui.ScreenshotListView{Dir: dir}, nil
		}
		return ui.ScreenshotListView{}, fmt.Errorf("app: 读取截图目录失败: %w", err)
	}
	shots := make([]ui.ScreenshotView, 0, len(entries))
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return ui.ScreenshotListView{}, err
		}
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".png") {
			continue
		}
		item := ui.ScreenshotView{Name: e.Name()}
		if info, err := e.Info(); err == nil {
			item.SizeBytes = info.Size()
		}
		shots = append(shots, item)
	}
	sort.Slice(shots, func(i, j int) bool { return shots[i].Name > shots[j].Name })
	return ui.ScreenshotListView{Dir: dir, Shots: shots}, nil
}

// screenshotPath 校验截图名并返回完整路径。
func (a *App) screenshotPath(name, file string) (string, error) {
	if file == "" || filepath.Base(file) != file || strings.ContainsAny(file, `/\`) || !strings.EqualFold(filepath.Ext(file), ".png") {
		return "", fmt.Errorf("app: 截图文件名非法: %q", file)
	}
	gameDir, err := a.instanceGameDir(name)
	if err != nil {
		return "", err
	}
	return filepath.Join(gameDir, "screenshots", file), nil
}

// cmdReadInstanceScreenshot 读取实例截图 PNG 字节。
func (a *App) cmdReadInstanceScreenshot(ctx context.Context, name, file string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := a.screenshotPath(name, file)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("app: 读取截图失败: %w", err)
	}
	if info.Size() > 32<<20 {
		return nil, fmt.Errorf("app: 截图文件过大（上限 32 MB）")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("app: 读取截图失败: %w", err)
	}
	return data, nil
}

// cmdDeleteInstanceScreenshot 删除实例截图。
func (a *App) cmdDeleteInstanceScreenshot(ctx context.Context, name, file string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, err := a.screenshotPath(name, file)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("app: 删除截图失败: %w", err)
	}
	return nil
}
