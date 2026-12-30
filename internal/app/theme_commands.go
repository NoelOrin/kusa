package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/theme"
)

// themeImageFilter 是背景图文件选择框的过滤条件。
const themeImageFilter = "图片 (*.png;*.jpg;*.jpeg;*.webp;*.gif)|*.png;*.jpg;*.jpeg;*.webp;*.gif"

// cmdSaveTheme 保存自定义主题到主题目录，写回配置并即时生效。
//
// 先解析一次主题（含背景图解码），确保坏主题不会落盘或写进配置；
// 内置主题名不可覆盖，避免破坏 9 套预设。
func (a *App) cmdSaveTheme(ctx context.Context, spec theme.Theme) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("app: 保存主题已取消: %w", err)
	}
	spec = spec.Normalize()
	if err := spec.Validate(); err != nil {
		return err
	}
	if theme.IsBuiltinName(spec.Name) {
		return fmt.Errorf("app: 主题名 %q 是内置主题，请换一个名称", spec.Name)
	}
	if _, err := theme.Resolve(spec, a.DataDir); err != nil {
		return err
	}
	if _, err := theme.Save(filepath.Join(a.DataDir, theme.DirName), spec); err != nil {
		return err
	}
	if a.Themes == nil {
		a.Themes = map[string]theme.Theme{}
	}
	a.Themes[spec.Name] = spec
	cfg := a.configSnapshot()
	cfg.Theme = spec
	return a.SetConfig(ctx, cfg)
}

// cmdSetThemeMode 只切换当前主题的明暗模式并持久化，保留主题色与其他外观。
func (a *App) cmdSetThemeMode(ctx context.Context, mode string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("app: 切换主题模式已取消: %w", err)
	}
	m := theme.Mode(strings.TrimSpace(mode))
	if m != theme.ModeLight && m != theme.ModeDark {
		return fmt.Errorf("app: 不支持的明暗模式 %q", mode)
	}
	cfg := a.configSnapshot()
	cfg.Theme.Mode = m
	return a.SetConfig(ctx, cfg)
}

// cmdDeleteTheme 删除自定义主题；删掉的是当前生效主题时恢复默认主题。
func (a *App) cmdDeleteTheme(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("app: 删除主题已取消: %w", err)
	}
	if theme.IsBuiltinName(name) {
		return fmt.Errorf("app: 内置主题 %q 不可删除", name)
	}
	if _, ok := a.Themes[name]; !ok {
		return fmt.Errorf("app: 未知主题 %q", name)
	}
	if _, err := theme.Remove(filepath.Join(a.DataDir, theme.DirName), name); err != nil {
		return err
	}
	delete(a.Themes, name)

	cfg := a.configSnapshot()
	if cfg.Theme.Name != name {
		return nil
	}
	cfg.Theme = theme.Launcher()
	return a.SetConfig(ctx, cfg)
}

// cmdResetTheme 把主题恢复为启动器默认主题。
func (a *App) cmdResetTheme(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("app: 恢复默认主题已取消: %w", err)
	}
	cfg := a.configSnapshot()
	cfg.Theme = theme.Launcher()
	return a.SetConfig(ctx, cfg)
}

// cmdSelectImageFile 弹出仅图片过滤的文件选择框；用户取消时返回空路径与 nil。
func (a *App) cmdSelectImageFile(ctx context.Context) (string, error) {
	path, err := a.Platform.OpenFile(ctx, platform.FileDialogSpec{Title: "kusa", Filter: themeImageFilter})
	if errors.Is(err, platform.ErrDialogCanceled) {
		return "", nil
	}
	return path, err
}
