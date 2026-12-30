package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/NoelOrin/kusa/internal/mc/instance"
	modmeta "github.com/NoelOrin/kusa/internal/mc/instance/mods"
	"github.com/NoelOrin/kusa/internal/mc/link"
	"github.com/NoelOrin/kusa/internal/mc/saves"
	"github.com/NoelOrin/kusa/internal/platform"
)

// instanceLayout 返回实例的目录布局。
func (a *App) instanceLayout(ctx context.Context, name string) (instance.Instance, instance.Layout, error) {
	inst, err := a.instances.Get(ctx, name)
	if err != nil {
		return instance.Instance{}, instance.Layout{}, err
	}
	dir, err := a.instances.Dir(inst.Name)
	if err != nil {
		return instance.Instance{}, instance.Layout{}, err
	}
	return inst, instance.LayoutFor(dir, inst), nil
}

// cmdImportMod 把本地 mod 文件复制到实例 mods 目录。
func (a *App) cmdImportMod(ctx context.Context, name, path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("app: mod 文件路径不能为空")
	}
	_, layout, err := a.instanceLayout(ctx, name)
	if err != nil {
		return err
	}
	if _, err := modmeta.Import(ctx, path, layout.ModsDir); err != nil {
		return err
	}
	return nil
}

// cmdDeleteMod 删除实例 mods 目录下的 mod 文件。
func (a *App) cmdDeleteMod(ctx context.Context, name, fileName string) error {
	_, layout, err := a.instanceLayout(ctx, name)
	if err != nil {
		return err
	}
	return modmeta.Delete(ctx, layout.ModsDir, fileName)
}

// cmdTrashMod 把实例的 mod 文件移到回收站；平台不支持时返回包装后的 ErrUnsupported。
func (a *App) cmdTrashMod(ctx context.Context, name, fileName string) error {
	_, layout, err := a.instanceLayout(ctx, name)
	if err != nil {
		return err
	}
	return modmeta.Trash(ctx, layout.ModsDir, fileName, a.Platform.MoveToTrash)
}

// cmdDeleteSave 删除实例的指定存档。
func (a *App) cmdDeleteSave(ctx context.Context, name, id string) error {
	_, layout, err := a.instanceLayout(ctx, name)
	if err != nil {
		return err
	}
	return saves.Delete(ctx, layout.SavesDir, id)
}

// cmdTrashSave 把实例的存档目录移到回收站；平台不支持时返回包装后的 ErrUnsupported。
func (a *App) cmdTrashSave(ctx context.Context, name, id string) error {
	_, layout, err := a.instanceLayout(ctx, name)
	if err != nil {
		return err
	}
	return saves.Trash(ctx, layout.SavesDir, id, a.Platform.MoveToTrash)
}

// cmdExportSave 把指定存档导出为 zip。
func (a *App) cmdExportSave(ctx context.Context, name, id, dest string) error {
	if strings.TrimSpace(dest) == "" {
		return fmt.Errorf("app: 存档导出路径不能为空")
	}
	_, layout, err := a.instanceLayout(ctx, name)
	if err != nil {
		return err
	}
	return saves.Export(ctx, layout.SavesDir, id, dest)
}

// cmdUpdateServer 修改服务器名称与地址并刷新快照。
func (a *App) cmdUpdateServer(ctx context.Context, id int64, name, addr string) error {
	if _, err := link.Update(ctx, a.servers, id, name, addr); err != nil {
		return err
	}
	a.refreshServers(ctx)
	return nil
}

// cmdDeleteServer 删除服务器并刷新快照。
func (a *App) cmdDeleteServer(ctx context.Context, id int64) error {
	if err := link.Remove(ctx, a.servers, id); err != nil {
		return err
	}
	a.refreshServers(ctx)
	return nil
}

// cmdCopyServerAddr 把服务器地址写入系统剪贴板。
func (a *App) cmdCopyServerAddr(ctx context.Context, addr string) error {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return fmt.Errorf("app: 服务器地址不能为空")
	}
	if err := a.Platform.SetText(ctx, addr); err != nil {
		return fmt.Errorf("app: 复制服务器地址失败: %w", err)
	}
	return nil
}

// cmdRefreshInstances 刷新实例列表快照。
func (a *App) cmdRefreshInstances(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	a.refreshInstances(ctx)
	return nil
}

// cmdImportInstance 从实例压缩包导入并返回导入的实例名。
//
// 命令可能在后台 goroutine 执行，因此这里不直接改 UI 快照，由 UI 线程随后调用 RefreshInstances。
func (a *App) cmdImportInstance(ctx context.Context, path string) (string, error) {
	inst, err := a.instances.ImportArchive(ctx, path)
	if err != nil {
		return "", err
	}
	return inst.Name, nil
}

// cmdCopyInstance 复制实例并刷新快照。
func (a *App) cmdCopyInstance(ctx context.Context, from, to string) error {
	if _, err := a.instances.Copy(ctx, from, to); err != nil {
		return err
	}
	a.refreshInstances(ctx)
	return nil
}

// cmdExportModpack 把实例的 mods 与 config 导出为整合包 zip。
func (a *App) cmdExportModpack(ctx context.Context, name, dest string) error {
	if strings.TrimSpace(dest) == "" {
		return fmt.Errorf("app: 整合包导出路径不能为空")
	}
	task, taskCtx := a.beginTask(ctx, "导出整合包 "+name, "export", func(rctx context.Context) error {
		return a.cmdExportModpack(rctx, name, dest)
	})
	err := a.instances.Export(taskCtx, name, dest, instance.ExportOptions{IncludeMods: true, IncludeConfigs: true}, func(p instance.ExportProgress) {
		a.tasks.Update(task, p.Current, int64(p.Done), int64(p.Total), 0)
	})
	a.tasks.Finish(task, err)
	return err
}

// cmdSelectSavePath 弹出保存文件对话框，用于导出 zip；取消时返回空路径与 nil。
func (a *App) cmdSelectSavePath(ctx context.Context, defaultName string) (string, error) {
	spec := platform.FileDialogSpec{Title: "kusa", Filter: "*.zip"}
	if strings.TrimSpace(defaultName) != "" {
		spec.DefaultPath = defaultName
	}
	path, err := a.Platform.SaveFile(ctx, spec)
	if errors.Is(err, platform.ErrDialogCanceled) {
		return "", nil
	}
	return path, err
}
