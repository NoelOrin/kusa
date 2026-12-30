package loader

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// labymodResolver 处理 LabyMod 4 的通道版本与直出版本清单。
type labymodResolver struct {
	env
}

// Kind 返回解析器对应的加载器类型。
func (r *labymodResolver) Kind() Kind { return LabyMod }

// labymodManifest 是 LabyMod latest.json 的结构。
type labymodManifest struct {
	LabyModVersion    string `json:"labyModVersion"`
	CommitReference   string `json:"commitReference"`
	ReleaseTime       int64  `json:"releaseTime"`
	MinecraftVersions []struct {
		Version string `json:"version"`
	} `json:"minecraftVersions"`
}

// labymodChannels 是 LabyMod 的固定通道与 latest 清单地址。
var labymodChannels = []struct {
	name        string
	releaseType string
	url         string
}{
	{"production", "stable", "https://releases.r2.labymod.net/api/v1/manifest/production/latest.json"},
	{"snapshot", "snapshot", "https://releases.r2.labymod.net/api/v1/manifest/snapshot/latest.json"},
}

// Versions 获取指定游戏版本的 LabyMod 通道列表。
func (r *labymodResolver) Versions(ctx context.Context, gameVersion string) ([]Entry, error) {
	if strings.TrimSpace(gameVersion) == "" {
		return nil, fmt.Errorf("loader: LabyMod 需要游戏版本")
	}
	urls := make([]string, 0, len(labymodChannels))
	for _, channel := range labymodChannels {
		urls = append(urls, channel.url)
	}
	datas, _, err := r.fetchGroups(ctx, urls, nil)
	if err != nil {
		return nil, fmt.Errorf("loader: 获取 LabyMod 版本列表失败: %w", err)
	}
	entries := make([]Entry, 0, len(datas))
	for i, data := range datas {
		var manifest labymodManifest
		if err := json.Unmarshal(data, &manifest); err != nil {
			return nil, fmt.Errorf("loader: 解析 LabyMod %s 清单失败: %w", labymodChannels[i].name, err)
		}
		if manifest.CommitReference == "" {
			return nil, fmt.Errorf("loader: LabyMod %s 清单缺少 commitReference: %w", labymodChannels[i].name, ErrInvalidProfile)
		}
		matched := false
		for _, mc := range manifest.MinecraftVersions {
			if strings.EqualFold(mc.Version, gameVersion) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		releaseTime := ""
		if manifest.ReleaseTime > 0 {
			releaseTime = time.UnixMilli(manifest.ReleaseTime).UTC().Format(time.RFC3339)
		}
		entries = append(entries, Entry{
			Kind:        LabyMod,
			GameVersion: gameVersion,
			Version:     manifest.CommitReference,
			ReleaseType: labymodChannels[i].releaseType,
			ReleaseTime: releaseTime,
			DisplayName: manifest.LabyModVersion,
		})
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("loader: LabyMod %s 没有可用版本: %w", gameVersion, ErrNotFound)
	}
	return entries, nil
}

// Resolve 获取 LabyMod 版本清单并生成直出 Profile。
func (r *labymodResolver) Resolve(ctx context.Context, spec Spec, _ ResolveOptions) (Profile, error) {
	if err := spec.Validate(); err != nil {
		return Profile{}, err
	}
	if spec.Kind != LabyMod {
		return Profile{}, fmt.Errorf("loader: LabyMod 解析器不能处理 %s: %w", spec.Kind, ErrUnsupported)
	}
	entries, err := r.Versions(ctx, spec.GameVersion)
	if err != nil {
		return Profile{}, err
	}
	commitRef := spec.LoaderVersion
	var target *Entry
	if commitRef == "" {
		for i := range entries {
			if entries[i].ReleaseType == "stable" {
				target = &entries[i]
				break
			}
		}
		if target == nil {
			target = &entries[0]
		}
	} else {
		for i := range entries {
			if entries[i].Version == commitRef {
				target = &entries[i]
				break
			}
		}
	}
	if target == nil {
		return Profile{}, fmt.Errorf("loader: LabyMod %s 未找到版本 %s: %w", spec.GameVersion, commitRef, ErrNotFound)
	}
	channel := "production"
	if target.ReleaseType == "snapshot" {
		channel = "snapshot"
	}
	safeGame := strings.ReplaceAll(spec.GameVersion, "∞", "infinite")
	url := fmt.Sprintf("https://releases.r2.labymod.net/api/v1/download/manifest/labymod4/%s/%s/%s.json", channel, safeGame, target.Version)
	data, _, err := r.fetchGroups(ctx, []string{url}, nil)
	if err != nil {
		return Profile{}, fmt.Errorf("loader: 获取 LabyMod 版本清单失败: %w", err)
	}
	resolved := spec
	resolved.LoaderVersion = target.Version
	profile, err := directProfile(resolved, data[0])
	if err != nil {
		return Profile{}, fmt.Errorf("loader: LabyMod 版本清单非法: %w", err)
	}
	return profile, nil
}
