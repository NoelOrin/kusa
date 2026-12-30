package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/mc/loader"
	"github.com/NoelOrin/kusa/internal/mc/version"
)

type mapFetcher struct {
	bodies map[string]string
	err    error
}

func (f mapFetcher) Fetch(_ context.Context, rawURL string) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	for prefix, body := range f.bodies {
		if strings.Contains(rawURL, prefix) {
			return []byte(body), nil
		}
	}
	return nil, errors.New("unexpected url " + rawURL)
}

func TestCmdListMinecraftVersions(t *testing.T) {
	fetcher := mapFetcher{bodies: map[string]string{
		"version_manifest": "{\"latest\":{\"release\":\"1.20.4\"},\"versions\":[{\"id\":\"1.20.4\",\"type\":\"release\"},{\"id\":\"24w03a\",\"type\":\"snapshot\"},{\"id\":\"\",\"type\":\"\"}]}",
	}}
	catalog, err := version.NewCatalog(version.CatalogOptions{Fetcher: fetcher})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{catalog: catalog}
	views, err := a.cmdListMinecraftVersions(context.Background())
	if err != nil {
		t.Fatalf("cmdListMinecraftVersions: %v", err)
	}
	if len(views) != 2 || views[0].ID != "1.20.4" || views[0].Type != "release" || views[1].ID != "24w03a" || views[1].Type != "snapshot" {
		t.Fatalf("版本列表 = %+v", views)
	}
	a.catalog = nil
	if _, err := a.cmdListMinecraftVersions(context.Background()); err == nil {
		t.Fatal("未启动时应返回错误")
	}
}

func TestCmdListLoaderVersions(t *testing.T) {
	fetcher := mapFetcher{bodies: map[string]string{
		"meta.fabricmc.net": "[{\"loader\":{\"version\":\"0.15.11\",\"stable\":true}},{\"loader\":{\"version\":\"0.15.10\",\"stable\":false}},{\"loader\":{\"version\":\"\",\"stable\":false}}]",
	}}
	registry := loader.NewRegistry(fetcher, config.Default())
	a := &App{loaders: registry}
	views, err := a.cmdListLoaderVersions(context.Background(), "fabric", "1.20.4")
	if err != nil {
		t.Fatalf("cmdListLoaderVersions: %v", err)
	}
	if len(views) != 2 || views[0].Version != "0.15.11" || views[0].ReleaseType != "stable" ||
		views[1].Version != "0.15.10" || views[1].ReleaseType != "beta" {
		t.Fatalf("加载器版本 = %+v", views)
	}
	if views, err := a.cmdListLoaderVersions(context.Background(), "vanilla", "1.20.4"); err != nil || len(views) != 0 {
		t.Fatalf("原版应返回空列表: %+v %v", views, err)
	}
	if _, err := a.cmdListLoaderVersions(context.Background(), "fabric", ""); err == nil {
		t.Fatal("缺游戏版本应报错")
	}
	if _, err := a.cmdListLoaderVersions(context.Background(), "cleanroom", "1.20.4"); err == nil {
		t.Fatal("不支持的加载器应返回清晰错误")
	}
}

func TestCmdListVersionsWrapsFetcherErrors(t *testing.T) {
	fetcher := mapFetcher{err: errors.New("network down")}
	catalog, _ := version.NewCatalog(version.CatalogOptions{Fetcher: fetcher})
	a := &App{catalog: catalog}
	if _, err := a.cmdListMinecraftVersions(context.Background()); err == nil {
		t.Fatal("拉取失败应返回错误")
	}
	registry := loader.NewRegistry(fetcher, config.Default())
	a.loaders = registry
	if _, err := a.cmdListLoaderVersions(context.Background(), "fabric", "1.20.4"); err == nil {
		t.Fatal("加载器拉取失败应返回错误")
	}
}
