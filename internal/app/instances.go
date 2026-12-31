package app

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/NoelOrin/kusa/internal/log"
	"github.com/NoelOrin/kusa/internal/mc/instance"
	modmeta "github.com/NoelOrin/kusa/internal/mc/instance/mods"
	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/store"
	"github.com/NoelOrin/kusa/internal/ui"
)

func (a *App) cmdGetInstanceMods(ctx context.Context, name string) ([]ui.ModView, error) {
	layout, err := a.instances.Layout(name)
	if err != nil {
		return nil, err
	}
	mods, errs, err := modmeta.ScanDir(ctx, layout.ModsDir)
	if err != nil {
		return nil, err
	}
	views := make([]ui.ModView, 0, len(mods)+len(errs))
	for _, m := range mods {
		displayName := m.Name
		if displayName == "" {
			displayName = m.FileName
		}
		views = append(views, ui.ModView{
			FileName: m.FileName, Name: displayName, Version: m.Version, ModID: m.ModID, Enabled: !m.Disabled,
		})
	}
	// 无法解析的 jar 仍作为错误条目展示，便于定位与删除，不阻断其余 mod 的列表。
	for _, fe := range errs {
		views = append(views, ui.ModView{
			FileName: fe.FileName, Name: fe.FileName,
			Enabled: !strings.HasSuffix(strings.ToLower(fe.FileName), ".disabled"),
			Err:     fe.Err.Error(),
		})
	}
	sort.Slice(views, func(i, j int) bool { return views[i].FileName < views[j].FileName })
	return views, nil
}

// cmdSetModEnabled 启用或禁用实例 mod。
func (a *App) cmdSetModEnabled(ctx context.Context, name, fileName string, enabled bool) error {
	if fileName == "" || filepath.Base(fileName) != fileName {
		return fmt.Errorf("app: mod 文件名非法: %q", fileName)
	}
	layout, err := a.instances.Layout(name)
	if err != nil {
		return err
	}
	_, err = modmeta.SetEnabled(ctx, filepath.Join(layout.ModsDir, fileName), enabled)
	return err
}

// cmdSaveInstance 保存实例设置并刷新快照。
func (a *App) cmdSaveInstance(ctx context.Context, s ui.InstanceSettingsView) error {
	inst, err := a.instances.Get(ctx, s.Name)
	if err != nil {
		return err
	}
	if inst.Isolated != s.Isolated {
		if err := a.guardInstanceNotRunning(s.Name); err != nil {
			return err
		}
	}
	dir, err := a.instances.Dir(inst.Name)
	if err != nil {
		return err
	}
	oldLayout := instance.LayoutFor(a.Root, dir, inst.Isolated)
	newLayout := instance.LayoutFor(a.Root, dir, s.Isolated)
	undo, err := instance.MigrateData(oldLayout, newLayout)
	if err != nil {
		return err
	}
	inst.Isolated = s.Isolated
	mode := s.MemoryMode
	if mode == "" {
		if s.MemoryMB > 0 {
			mode = memory.InstanceCustom
		} else {
			mode = memory.InstanceFollow
		}
	}
	inst.MemoryMode = mode
	inst.MemoryMB = s.MemoryMB
	inst.JavaPath = strings.TrimSpace(s.JavaPath)
	inst.GPUPreference = platform.GPUPref(strings.TrimSpace(s.GPUPreference))
	inst.ExtraJVM = strings.Fields(s.ExtraJVM)
	inst.ExtraGame = strings.Fields(s.ExtraGame)
	inst.WindowWidth = s.WindowWidth
	inst.WindowHeight = s.WindowHeight
	inst.AutoJoinServer = strings.TrimSpace(s.AutoJoinServer)
	inst.MemoryInitialMB = s.MemoryInitialMB
	inst.LockMemory = triStateBool(s.LockMemory)
	inst.CustomInfo = strings.TrimSpace(s.CustomInfo)
	inst.PreLaunchCommand = strings.TrimSpace(s.PreLaunchCommand)
	inst.PreLaunchWait = triStateBool(s.PreLaunchWait)
	inst.ProcessPriority = strings.TrimSpace(s.ProcessPriority)
	inst.IPStack = strings.TrimSpace(s.IPStack)
	inst.WindowTitle = strings.TrimSpace(s.WindowTitle)
	inst.DisableCrashAnalysis = triStateBool(s.DisableCrashAnalysis)
	switch s.Fullscreen {
	case ui.FullscreenOn:
		v := true
		inst.Fullscreen = &v
	case ui.FullscreenOff:
		v := false
		inst.Fullscreen = &v
	default:
		inst.Fullscreen = nil
	}
	if err := a.instances.Save(ctx, inst); err != nil {
		_ = undo()
		return err
	}
	a.markInstancesDirty()
	return nil
}

// triStateBool 把界面三态（空=继承 / on / off）转成实例覆盖指针。
func triStateBool(raw string) *bool {
	switch raw {
	case ui.FullscreenOn:
		v := true
		return &v
	case ui.FullscreenOff:
		v := false
		return &v
	default:
		return nil
	}
}

// cmdRenameInstance 重命名实例并刷新快照；分类、收藏等元数据随 instance.json 一起迁移。
func (a *App) cmdRenameInstance(ctx context.Context, from, to string) error {
	if err := a.guardInstanceNotRunning(from); err != nil {
		return err
	}
	if _, err := a.instances.Rename(ctx, from, to); err != nil {
		return err
	}
	a.markInstancesDirty()
	return nil
}

// migrateLegacyInstanceMeta 把 schema v1 的实例分类归属与实例收藏迁入 instance.json。
func (a *App) migrateLegacyInstanceMeta(ctx context.Context) {
	if a.Store == nil || a.instances == nil {
		return
	}
	cats, favs := a.Store.TakeLegacyInstanceMeta()
	for name, cat := range cats {
		inst, err := a.instances.Get(ctx, name)
		if err != nil {
			continue
		}
		inst.Category = cat
		if err := a.instances.Save(ctx, inst); err != nil && a.Log != nil {
			a.Log.Warn("迁移实例分类失败", log.KeyInstance, name, log.KeyErr, err)
		}
	}
	for _, f := range favs {
		inst, err := a.instances.Get(ctx, f.ProjectID)
		if err != nil {
			continue
		}
		if inst.Favorite {
			continue
		}
		inst.Favorite = true
		if err := a.instances.Save(ctx, inst); err != nil && a.Log != nil {
			a.Log.Warn("迁移实例收藏失败", log.KeyInstance, f.ProjectID, log.KeyErr, err)
		}
	}
}

// cmdCreateInstanceCategory 新建自定义实例分类并刷新快照。
func (a *App) cmdCreateInstanceCategory(ctx context.Context, name string) error {
	if a.Store == nil {
		return fmt.Errorf("app: 分类存储尚未初始化")
	}
	if _, err := a.Store.AddCategory(ctx, strings.TrimSpace(name), ""); err != nil {
		return err
	}
	a.markInstancesDirty()
	return nil
}

// cmdRenameInstanceCategory 重命名自定义分类并刷新快照。
func (a *App) cmdRenameInstanceCategory(ctx context.Context, from, to string) error {
	if a.Store == nil {
		return fmt.Errorf("app: 分类存储尚未初始化")
	}
	if err := a.Store.RenameCategory(ctx, from, to); err != nil {
		return err
	}
	if err := a.instances.UpdateCategory(ctx, from, to); err != nil {
		_ = a.Store.RenameCategory(ctx, to, from)
		return err
	}
	a.markInstancesDirty()
	return nil
}

// cmdDeleteInstanceCategory 删除自定义分类（实例回到未分类）并刷新快照。
func (a *App) cmdDeleteInstanceCategory(ctx context.Context, name string) error {
	if a.Store == nil {
		return fmt.Errorf("app: 分类存储尚未初始化")
	}
	if err := a.Store.DeleteCategory(ctx, name); err != nil {
		return err
	}
	if err := a.instances.UpdateCategory(ctx, name, ""); err != nil {
		if _, addErr := a.Store.AddCategory(ctx, name, ""); addErr != nil && a.Log != nil {
			a.Log.Warn("恢复分类失败", "category", name, log.KeyErr, addErr)
		}
		return err
	}
	a.markInstancesDirty()
	return nil
}

// cmdSetInstanceCategory 设置实例所属自定义分类；空字符串表示移出分类。
func (a *App) cmdSetInstanceCategory(ctx context.Context, instance, category string) error {
	if a.Store == nil {
		return fmt.Errorf("app: 分类存储尚未初始化")
	}
	if category != "" {
		cats, err := a.Store.Categories(ctx)
		if err != nil {
			return err
		}
		found := false
		for _, c := range cats {
			if c.Name == category {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("app: 分类 %q: %w", category, store.ErrNotFound)
		}
	}
	inst, err := a.instances.Get(ctx, instance)
	if err != nil {
		return err
	}
	inst.Category = category
	if err := a.instances.Save(ctx, inst); err != nil {
		return err
	}
	a.markInstancesDirty()
	return nil
}

// cmdToggleInstanceFavorite 切换实例收藏状态并刷新快照。
func (a *App) cmdToggleInstanceFavorite(ctx context.Context, name string) error {
	inst, err := a.instances.Get(ctx, name)
	if err != nil {
		return err
	}
	inst.Favorite = !inst.Favorite
	if err := a.instances.Save(ctx, inst); err != nil {
		return err
	}
	a.markInstancesDirty()
	return nil
}

// cmdSetInstanceHidden 设置实例隐藏标记并刷新快照。
func (a *App) cmdSetInstanceHidden(ctx context.Context, name string, hidden bool) error {
	inst, err := a.instances.Get(ctx, name)
	if err != nil {
		return err
	}
	inst.Hidden = hidden
	if err := a.instances.Save(ctx, inst); err != nil {
		return err
	}
	a.markInstancesDirty()
	return nil
}

// cmdDeleteInstance 删除实例并刷新快照。
func (a *App) cmdDeleteInstance(ctx context.Context, name string) error {
	if err := a.guardInstanceNotRunning(name); err != nil {
		return err
	}
	if err := a.instances.Delete(ctx, name); err != nil {
		return err
	}
	a.markInstancesDirty()
	return nil
}

// cmdTrashInstance 把实例目录移到回收站并刷新快照；平台不支持时返回包装后的 ErrUnsupported。
func (a *App) cmdTrashInstance(ctx context.Context, name string) error {
	if err := a.guardInstanceNotRunning(name); err != nil {
		return err
	}
	if err := a.instances.Trash(ctx, name, a.Platform.MoveToTrash); err != nil {
		return err
	}
	a.markInstancesDirty()
	return nil
}

// cmdExportInstance 导出实例 zip 并登记任务进度。
func (a *App) cmdExportInstance(ctx context.Context, name, dest string) error {
	task, taskCtx := a.beginTask(ctx, "导出 "+name, "export", func(rctx context.Context) error {
		return a.cmdExportInstance(rctx, name, dest)
	})
	opts := instance.ExportOptions{IncludeSaves: true, IncludeMods: true, IncludeConfigs: true}
	err := a.instances.Export(taskCtx, name, dest, opts, func(p instance.ExportProgress) {
		a.tasks.Update(task, p.Current, int64(p.Done), int64(p.Total), 0)
	})
	a.tasks.Finish(task, err)
	return err
}
