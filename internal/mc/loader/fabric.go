package loader

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// fabricResolver 处理 Fabric 与 Legacy Fabric 的 meta v2 接口。
type fabricResolver struct {
	env
	legacy bool
}

// Kind 返回解析器对应的加载器类型。
func (r *fabricResolver) Kind() Kind {
	if r.legacy {
		return LegacyFabric
	}
	return Fabric
}

// host 返回 meta 服务主机。
func (r *fabricResolver) host() string {
	if r.legacy {
		return "meta.legacyfabric.net"
	}
	return "meta.fabricmc.net"
}

// Versions 获取指定游戏版本的加载器版本列表。
func (r *fabricResolver) Versions(ctx context.Context, gameVersion string) ([]Entry, error) {
	if strings.TrimSpace(gameVersion) == "" {
		return nil, fmt.Errorf("loader: %s 需要游戏版本", r.Kind())
	}
	if r.legacy && gameAtLeast(gameVersion, "1.13") {
		return nil, fmt.Errorf("loader: LegacyFabric 不支持游戏版本 %s: %w", gameVersion, ErrUnsupported)
	}
	official := []string{fmt.Sprintf("https://%s/v2/versions/loader/%s", r.host(), gameVersion)}
	var mirror []string
	if !r.legacy {
		mirror = []string{fmt.Sprintf("https://bmclapi2.bangbang93.com/fabric-meta/v2/versions/loader/%s", gameVersion)}
	}
	datas, _, err := r.fetchGroups(ctx, official, mirror)
	if err != nil {
		return nil, fmt.Errorf("loader: 获取 %s 版本列表失败: %w", r.Kind(), err)
	}
	var raw []struct {
		Loader struct {
			Version string `json:"version"`
			Stable  bool   `json:"stable"`
		} `json:"loader"`
	}
	if err := json.Unmarshal(datas[0], &raw); err != nil {
		return nil, fmt.Errorf("loader: 解析 %s 版本列表失败: %w", r.Kind(), err)
	}
	entries := make([]Entry, 0, len(raw))
	for _, item := range raw {
		if item.Loader.Version == "" {
			continue
		}
		releaseType := "beta"
		if item.Loader.Stable {
			releaseType = "stable"
		}
		entries = append(entries, Entry{
			Kind:        r.Kind(),
			GameVersion: gameVersion,
			Version:     item.Loader.Version,
			ReleaseType: releaseType,
		})
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("loader: %s %s 没有可用版本: %w", r.Kind(), gameVersion, ErrNotFound)
	}
	return entries, nil
}

// Resolve 获取加载器的 profile JSON 并校验生成 Profile。
func (r *fabricResolver) Resolve(ctx context.Context, spec Spec, _ ResolveOptions) (Profile, error) {
	if err := spec.Validate(); err != nil {
		return Profile{}, err
	}
	if spec.Kind != r.Kind() {
		return Profile{}, fmt.Errorf("loader: %s 解析器不能处理 %s: %w", r.Kind(), spec.Kind, ErrUnsupported)
	}
	entries, err := r.Versions(ctx, spec.GameVersion)
	if err != nil {
		return Profile{}, err
	}
	loaderVersion := spec.LoaderVersion
	if loaderVersion == "" {
		loaderVersion = selectDefaultEntry(entries).Version
	} else {
		found := false
		for _, entry := range entries {
			if entry.Version == loaderVersion {
				found = true
				break
			}
		}
		if !found {
			return Profile{}, fmt.Errorf("loader: %s 未找到版本 %s: %w", r.Kind(), loaderVersion, ErrNotFound)
		}
	}
	official := []string{fmt.Sprintf("https://%s/v2/versions/loader/%s/%s/profile/json", r.host(), spec.GameVersion, loaderVersion)}
	var mirror []string
	if !r.legacy {
		mirror = []string{fmt.Sprintf("https://bmclapi2.bangbang93.com/fabric-meta/v2/versions/loader/%s/%s/profile/json", spec.GameVersion, loaderVersion)}
	}
	datas, _, err := r.fetchGroups(ctx, official, mirror)
	if err != nil {
		return Profile{}, fmt.Errorf("loader: 获取 %s 版本清单失败: %w", r.Kind(), err)
	}
	resolved := spec
	resolved.LoaderVersion = loaderVersion
	profile, err := directProfile(resolved, datas[0])
	if err != nil {
		return Profile{}, fmt.Errorf("loader: %s 版本清单非法: %w", r.Kind(), err)
	}
	return profile, nil
}
