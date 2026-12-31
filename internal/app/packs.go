package app

import (
	"context"

	"github.com/NoelOrin/kusa/internal/mc/instance/packs"
	"github.com/NoelOrin/kusa/internal/ui"
)

// cmdListInstancePacks 列出实例的资源包或光影包。
func (a *App) cmdListInstancePacks(ctx context.Context, name, kind string) (ui.PackListView, error) {
	layout, err := a.instances.Layout(name)
	if err != nil {
		return ui.PackListView{}, err
	}
	dir, err := packs.Dir(layout.GameDir, kind)
	if err != nil {
		return ui.PackListView{}, err
	}
	items, err := packs.List(ctx, layout.GameDir, kind)
	if err != nil {
		return ui.PackListView{}, err
	}
	views := make([]ui.PackView, 0, len(items))
	for _, it := range items {
		views = append(views, ui.PackView{Name: it.Name, IsDir: it.IsDir, SizeBytes: it.SizeBytes})
	}
	return ui.PackListView{Dir: dir, Packs: views}, nil
}

// cmdImportInstancePack 导入资源包或光影包。
func (a *App) cmdImportInstancePack(ctx context.Context, name, kind, path string) error {
	layout, err := a.instances.Layout(name)
	if err != nil {
		return err
	}
	return packs.Import(ctx, layout.GameDir, kind, path)
}

// cmdDeleteInstancePack 删除资源包或光影包。
func (a *App) cmdDeleteInstancePack(ctx context.Context, name, kind, item string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	layout, err := a.instances.Layout(name)
	if err != nil {
		return err
	}
	return packs.Delete(layout.GameDir, kind, item)
}
