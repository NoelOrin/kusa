package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/NoelOrin/kusa/internal/mc/loader"
	"github.com/NoelOrin/kusa/internal/ui"
)

// cmdListMinecraftVersions 返回 Mojang 版本清单中的游戏版本。
func (a *App) cmdListMinecraftVersions(ctx context.Context) ([]ui.VersionOptionView, error) {
	if a.catalog == nil {
		return nil, fmt.Errorf("app: 尚未启动")
	}
	list, err := a.catalog.List(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]ui.VersionOptionView, 0, len(list.Versions))
	for _, v := range list.Versions {
		if v.ID == "" {
			continue
		}
		views = append(views, ui.VersionOptionView{ID: v.ID, Type: v.Type, URL: v.URL, ReleaseTime: v.ReleaseTime})
	}
	return views, nil
}

// cmdListLoaderVersions 返回指定加载器与游戏版本的可用版本。
func (a *App) cmdListLoaderVersions(ctx context.Context, loaderID, gameVersion string) ([]ui.LoaderVersionView, error) {
	loaderID = strings.TrimSpace(loaderID)
	gameVersion = strings.TrimSpace(gameVersion)
	if loaderID == "" || loaderID == string(loader.Vanilla) {
		return nil, nil
	}
	if gameVersion == "" {
		return nil, fmt.Errorf("app: 获取加载器版本需要游戏版本")
	}
	if a.loaders == nil {
		return nil, fmt.Errorf("app: 尚未启动")
	}
	entries, err := a.loaders.Versions(ctx, loader.Kind(loaderID), gameVersion)
	if err != nil {
		return nil, err
	}
	views := make([]ui.LoaderVersionView, 0, len(entries))
	for _, entry := range entries {
		if entry.Version == "" {
			continue
		}
		views = append(views, ui.LoaderVersionView{
			Version: entry.Version, ReleaseType: entry.ReleaseType,
			RequiredForgeVersion: entry.RequiredForgeVersion, RequiredNeoForgeVersion: entry.RequiredNeoForgeVersion,
		})
	}
	return views, nil
}
