package loader

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"strings"
)

// PackageFile 是「安装包」分组页面可另存的安装器文件。
type PackageFile struct {
	Kind Kind
	// GameVersion 是所属游戏版本；Fabric/LegacyFabric/LabyMod 的安装器不区分游戏版本，为空。
	GameVersion string
	// Version 是列表展示的安装器或加载器版本。
	Version string
	// ReleaseType 是 stable/beta/alpha 等发布类型。
	ReleaseType string
	// URL 是安装器下载地址。
	URL string
	// FileName 是另存时的默认文件名。
	FileName string
}

// Installers 返回与游戏版本无关的安装器列表（Fabric、Legacy Fabric、LabyMod）。
// 其他加载器按游戏版本从 Versions 获取条目并读取 InstallerJarURL。
func (r *Registry) Installers(ctx context.Context, kind Kind) ([]PackageFile, error) {
	switch kind {
	case Fabric, LegacyFabric:
		return r.fabricInstallers(ctx, kind)
	case LabyMod:
		return labyModInstallers(), nil
	default:
		return nil, fmt.Errorf("loader: %s 的安装器列表需要游戏版本: %w", kind, ErrUnsupported)
	}
}

// fabricInstallers 拉取 Fabric 或 Legacy Fabric 的安装器版本列表。
func (r *Registry) fabricInstallers(ctx context.Context, kind Kind) ([]PackageFile, error) {
	if r.fetcher == nil {
		return nil, fmt.Errorf("loader: 缺少网络适配器: %w", ErrUnsupported)
	}
	host := "meta.fabricmc.net"
	if kind == LegacyFabric {
		host = "meta.legacyfabric.net"
	}
	official := []string{"https://" + host + "/v2/versions"}
	var mirror []string
	if kind == Fabric {
		mirror = []string{"https://bmclapi2.bangbang93.com/fabric-meta/v2/versions"}
	}
	e := env{fetcher: r.fetcher, preferMojang: r.preferMojang}
	datas, _, err := e.fetchGroups(ctx, official, mirror)
	if err != nil {
		return nil, fmt.Errorf("loader: 获取 %s 安装器列表失败: %w", kind, err)
	}
	var raw struct {
		Installer []struct {
			Version string `json:"version"`
			URL     string `json:"url"`
			Stable  bool   `json:"stable"`
		} `json:"installer"`
	}
	if err := json.Unmarshal(datas[0], &raw); err != nil {
		return nil, fmt.Errorf("loader: 解析 %s 安装器列表失败: %w", kind, err)
	}
	files := make([]PackageFile, 0, len(raw.Installer))
	for _, item := range raw.Installer {
		if item.Version == "" || item.URL == "" {
			continue
		}
		releaseType := "beta"
		if item.Stable {
			releaseType = "stable"
		}
		fileName := ""
		if parsed, parseErr := url.Parse(item.URL); parseErr == nil {
			fileName = path.Base(parsed.Path)
		}
		if fileName == "" || fileName == "." || fileName == "/" {
			fileName = "fabric-installer-" + strings.ReplaceAll(item.Version, "+build", "") + ".jar"
		}
		files = append(files, PackageFile{Kind: kind, Version: item.Version, ReleaseType: releaseType, URL: item.URL, FileName: fileName})
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("loader: %s 没有可用安装器: %w", kind, ErrNotFound)
	}
	return files, nil
}

// labyModInstallers 返回 LabyMod 4 的生产与快照通道安装器，与 PCL CE 提供的两个通道一致。
func labyModInstallers() []PackageFile {
	return []PackageFile{
		{Kind: LabyMod, Version: "Production", ReleaseType: "stable", URL: "https://releases.labymod.net/api/v1/installer/production/java", FileName: "LabyMod4ProductionInstaller.jar"},
		{Kind: LabyMod, Version: "Snapshot", ReleaseType: "beta", URL: "https://releases.labymod.net/api/v1/installer/snapshot/java", FileName: "LabyMod4SnapshotInstaller.jar"},
	}
}
