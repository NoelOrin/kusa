package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/NoelOrin/kusa/internal/mc/install"
	"github.com/NoelOrin/kusa/internal/mc/loader"
)

// cmdReinstallInstance 按实例当前游戏版本重装版本核心，并把加载器更新到最新版本；
// 实例目录里的存档、mods 与配置保持不变。
func (a *App) cmdReinstallInstance(ctx context.Context, name string) (err error) {
	if a.installer == nil || a.instances == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("app: 实例名称不能为空")
	}
	if _, err := a.instances.Get(ctx, name); err != nil {
		return err
	}
	if err := a.guardInstanceNotRunning(name); err != nil {
		return err
	}
	gameVersion, loaderID := a.instanceVersionInfo(name)
	gameVersion = strings.TrimSpace(gameVersion)
	if gameVersion == "" {
		return fmt.Errorf("app: 无法确定实例 %q 的 Minecraft 版本", name)
	}
	loaderID = strings.TrimSpace(loaderID)
	spec := install.VersionSpec{VersionID: gameVersion, TargetID: name}
	switch kind := loader.Kind(loaderID); kind {
	case "", loader.Vanilla:
	case loader.OptiFine:
		spec.UseOptiFine = true
	case loader.LiteLoader:
		spec.UseLiteLoader = true
	default:
		spec.Main = kind
	}
	defer a.markInstancesDirty()
	task, taskCtx := a.beginTask(ctx, "重装 "+name, "install", func(rctx context.Context) error {
		return a.cmdReinstallInstance(rctx, name)
	})
	_, err = a.installer.InstallSelected(taskCtx, spec, func(p install.Progress) {
		a.tasks.Update(task, "", int64(p.Done), int64(p.Total), 0)
	})
	a.tasks.Finish(task, err)
	return err
}
