package app

import (
	"context"
	"errors"
	"fmt"
	"os"

	"strings"

	"github.com/NoelOrin/kusa/internal/mc/saves"
	"github.com/NoelOrin/kusa/internal/ui"
)

// cmdListSaves 扫描实例存档目录。
func (a *App) cmdListSaves(ctx context.Context, name string) ([]ui.SaveView, error) {
	layout, err := a.instances.Layout(name)
	if err != nil {
		return nil, err
	}
	items, err := saves.Scan(ctx, layout.SavesDir)
	if err != nil && !errors.Is(err, saves.ErrNotFound) {
		// 单个存档目录损坏只跳过该存档，不阻断其余存档的列表展示。
		var scanErr *saves.ScanError
		if !errors.As(err, &scanErr) {
			return nil, err
		}
	}
	views := make([]ui.SaveView, 0, len(items))
	for _, item := range items {
		views = append(views, ui.SaveView{
			ID: item.ID, Name: item.Name, Dir: item.Dir, VersionName: item.VersionName,
			GameMode: saveGameMode(item.GameMode), LastPlayed: item.LastPlayed, SizeBytes: item.SizeBytes,
		})
	}
	return views, nil
}

// saveGameMode 把存档游戏模式转成稳定的标识串。
func saveGameMode(m saves.GameMode) string {
	switch m {
	case saves.GameModeCreative:
		return "creative"
	case saves.GameModeAdventure:
		return "adventure"
	case saves.GameModeSpectator:
		return "spectator"
	default:
		return "survival"
	}
}

// cmdImportSave 从目录或 zip 导入存档到实例。
func (a *App) cmdImportSave(ctx context.Context, name, path string) error {
	layout, err := a.instances.Layout(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(layout.SavesDir, 0o755); err != nil {
		return fmt.Errorf("app: 创建存档目录失败: %w", err)
	}
	_, err = saves.Import(ctx, path, layout.SavesDir)
	return err
}

// cmdRenameSave 重命名存档（目录改名并同步 level.dat 的 LevelName）。
func (a *App) cmdRenameSave(ctx context.Context, name, id, newName string) error {
	layout, err := a.instances.Layout(name)
	if err != nil {
		return err
	}
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return fmt.Errorf("app: 存档名称不能为空")
	}
	return saves.Rename(ctx, layout.SavesDir, id, newName)
}

// cmdCopySave 复制存档（含 level.dat 的 LevelName 同步）。
func (a *App) cmdCopySave(ctx context.Context, name, id, newName string) error {
	layout, err := a.instances.Layout(name)
	if err != nil {
		return err
	}
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return fmt.Errorf("app: 存档名称不能为空")
	}
	return saves.Copy(ctx, layout.SavesDir, id, newName)
}

// cmdListSaveDatapacks 列出存档的数据包。
func (a *App) cmdListSaveDatapacks(ctx context.Context, name, id string) ([]ui.SaveDatapackView, error) {
	layout, err := a.instances.Layout(name)
	if err != nil {
		return nil, err
	}
	items, err := saves.ListDatapacks(ctx, layout.SavesDir, id)
	if err != nil {
		return nil, err
	}
	views := make([]ui.SaveDatapackView, 0, len(items))
	for _, item := range items {
		views = append(views, ui.SaveDatapackView{Name: item.Name, IsDir: item.IsDir, SizeBytes: item.SizeBytes})
	}
	return views, nil
}

// cmdImportSaveDatapack 把 zip 文件或目录形态的数据包导入存档。
func (a *App) cmdImportSaveDatapack(ctx context.Context, name, id, path string) error {
	layout, err := a.instances.Layout(name)
	if err != nil {
		return err
	}
	return saves.ImportDatapack(ctx, layout.SavesDir, id, path)
}

// cmdDeleteSaveDatapack 删除存档的数据包。
func (a *App) cmdDeleteSaveDatapack(ctx context.Context, name, id, datapack string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	layout, err := a.instances.Layout(name)
	if err != nil {
		return err
	}
	return saves.DeleteDatapack(layout.SavesDir, id, datapack)
}
