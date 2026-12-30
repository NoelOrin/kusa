package loader

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// liteLoaderLatest 是 versions.json 中 com.mumfrey:liteloader 的 latest 项。
type liteLoaderLatest struct {
	Version    string          `json:"version"`
	Stream     string          `json:"stream"`
	MD5        string          `json:"md5"`
	Timestamp  int64           `json:"timestamp"`
	TweakClass string          `json:"tweakClass"`
	Libraries  json.RawMessage `json:"libraries"`
}

// liteLoaderVersions 是 LiteLoader 版本表。
type liteLoaderVersions struct {
	Versions map[string]struct {
		Artefacts map[string]struct {
			Latest *liteLoaderLatest `json:"latest"`
		} `json:"artefacts"`
		Snapshots map[string]struct {
			Latest *liteLoaderLatest `json:"latest"`
		} `json:"snapshots"`
	} `json:"versions"`
}

// liteloaderResolver 处理 LiteLoader（≤1.12.2）的版本表与直出清单。
type liteloaderResolver struct {
	env
}

// Kind 返回解析器对应的加载器类型。
func (r *liteloaderResolver) Kind() Kind { return LiteLoader }

// fetchVersions 获取并解析 LiteLoader 版本表。
func (r *liteloaderResolver) fetchVersions(ctx context.Context) (liteLoaderVersions, error) {
	official := []string{"https://dl.liteloader.com/versions/versions.json"}
	mirror := []string{"https://bmclapi2.bangbang93.com/maven/com/mumfrey/liteloader/versions.json"}
	datas, _, err := r.fetchGroups(ctx, official, mirror)
	if err != nil {
		return liteLoaderVersions{}, fmt.Errorf("loader: 获取 LiteLoader 版本列表失败: %w", err)
	}
	var payload liteLoaderVersions
	if err := json.Unmarshal(datas[0], &payload); err != nil {
		return liteLoaderVersions{}, fmt.Errorf("loader: 解析 LiteLoader 版本列表失败: %w", err)
	}
	return payload, nil
}

// latestEntry 取出某个游戏版本的 liteloader latest 项。
func (p liteLoaderVersions) latestEntry(gameVersion string) (*liteLoaderLatest, bool) {
	item, ok := p.Versions[gameVersion]
	if !ok {
		return nil, false
	}
	const key = "com.mumfrey:liteloader"
	if item.Artefacts != nil {
		real, ok := item.Artefacts[key]
		if !ok || real.Latest == nil {
			return nil, false
		}
		return real.Latest, true
	}
	real, ok := item.Snapshots[key]
	if !ok || real.Latest == nil {
		return nil, false
	}
	return real.Latest, true
}

// liteLoaderFileName 生成安装器文件名。
func liteLoaderFileName(gameVersion string) string {
	if gameVersion == "1.8" || gameVersion == "1.9" {
		return fmt.Sprintf("liteloader-installer-%s.0-00-SNAPSHOT.jar", gameVersion)
	}
	return fmt.Sprintf("liteloader-installer-%s-00-SNAPSHOT.jar", gameVersion)
}

// liteLoaderInstallerURL 返回 LiteLoader 安装器下载地址。
func liteLoaderInstallerURL(gameVersion, fileName string, legacy bool) string {
	if !legacy {
		subDir := "build/libs/"
		if gameVersion == "1.8" {
			subDir = "ant/dist/"
		}
		return fmt.Sprintf("http://jenkins.liteloader.com/job/LiteLoaderInstaller%%20%s/lastSuccessfulBuild/artifact/%s%s", gameVersion, subDir, fileName)
	}
	switch gameVersion {
	case "1.7.10", "1.7.2":
		return fmt.Sprintf("https://dl.liteloader.com/redist/%s/liteloader-installer-%s-04.jar", gameVersion, gameVersion)
	case "1.6.4":
		return "https://dl.liteloader.com/redist/1.6.4/liteloader-installer-1.6.4-01.jar"
	case "1.6.2":
		return "https://dl.liteloader.com/redist/1.6.2/liteloader-installer-1.6.2-04.jar"
	case "1.5.2":
		return "https://dl.liteloader.com/redist/1.5.2/liteloader-installer-1.5.2-01.jar"
	default:
		return ""
	}
}

// Versions 获取指定游戏版本的 LiteLoader 列表。
func (r *liteloaderResolver) Versions(ctx context.Context, gameVersion string) ([]Entry, error) {
	if strings.TrimSpace(gameVersion) == "" {
		return nil, fmt.Errorf("loader: LiteLoader 需要游戏版本")
	}
	if gameAtLeast(gameVersion, "1.13") {
		return nil, fmt.Errorf("loader: LiteLoader 不支持游戏版本 %s: %w", gameVersion, ErrUnsupported)
	}
	payload, err := r.fetchVersions(ctx)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(payload.Versions))
	for key := range payload.Versions {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return compareVersionStrings(keys[i], keys[j]) > 0 })
	entries := make([]Entry, 0, len(keys))
	for _, key := range keys {
		if strings.HasPrefix(key, "1.6") || strings.HasPrefix(key, "1.5") {
			continue
		}
		if key != gameVersion {
			continue
		}
		latest, ok := payload.latestEntry(key)
		if !ok || latest.Version == "" {
			continue
		}
		minor := 0
		if parts := strings.Split(key, "."); len(parts) > 1 {
			minor, _ = strconv.Atoi(parts[1])
		}
		legacy := minor < 8
		preview := strings.EqualFold(latest.Stream, "snapshot")
		releaseType := "stable"
		if preview {
			releaseType = "beta"
		}
		fileName := liteLoaderFileName(key)
		releaseTime := ""
		if latest.Timestamp > 0 {
			releaseTime = time.Unix(latest.Timestamp, 0).UTC().Format(time.RFC3339)
		}
		installerURL := liteLoaderInstallerURL(key, fileName, legacy)
		entries = append(entries, Entry{
			Kind:            LiteLoader,
			GameVersion:     key,
			Version:         latest.Version,
			ReleaseType:     releaseType,
			URL:             installerURL,
			InstallerJarURL: installerURL,
			ReleaseTime:     releaseTime,
			FileName:        fileName,
			LabelArgs:       map[string]string{"md5": latest.MD5},
		})
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("loader: LiteLoader %s 没有可用版本: %w", gameVersion, ErrNotFound)
	}
	return entries, nil
}

// Resolve 生成 LiteLoader 的直出版本清单。
func (r *liteloaderResolver) Resolve(ctx context.Context, spec Spec, _ ResolveOptions) (Profile, error) {
	if err := spec.Validate(); err != nil {
		return Profile{}, err
	}
	if spec.Kind != LiteLoader {
		return Profile{}, fmt.Errorf("loader: LiteLoader 解析器不能处理 %s: %w", spec.Kind, ErrUnsupported)
	}
	entries, err := r.Versions(ctx, spec.GameVersion)
	if err != nil {
		return Profile{}, err
	}
	loaderVersion := spec.LoaderVersion
	var target *Entry
	if loaderVersion == "" {
		target = &entries[0]
	} else {
		for i := range entries {
			if entries[i].Version == loaderVersion || entries[i].FileName == loaderVersion {
				target = &entries[i]
				break
			}
		}
	}
	if target == nil {
		return Profile{}, fmt.Errorf("loader: LiteLoader %s 未找到版本 %s: %w", spec.GameVersion, loaderVersion, ErrNotFound)
	}
	payload, err := r.fetchVersions(ctx)
	if err != nil {
		return Profile{}, err
	}
	latest, ok := payload.latestEntry(target.GameVersion)
	if !ok || latest.Version == "" {
		return Profile{}, fmt.Errorf("loader: LiteLoader %s 缺少版本元数据: %w", target.GameVersion, ErrNotFound)
	}
	manifest, err := buildLiteLoaderManifest(*target, *latest)
	if err != nil {
		return Profile{}, err
	}
	resolved := spec
	resolved.GameVersion = target.GameVersion
	resolved.LoaderVersion = target.Version
	profile, err := directProfile(resolved, manifest)
	if err != nil {
		return Profile{}, fmt.Errorf("loader: 生成 LiteLoader 清单失败: %w", err)
	}
	return profile, nil
}

// buildLiteLoaderManifest 生成 LiteLoader 版本清单。
func buildLiteLoaderManifest(entry Entry, latest liteLoaderLatest) ([]byte, error) {
	var libraries []json.RawMessage
	if len(latest.Libraries) > 0 && string(latest.Libraries) != "null" {
		if err := json.Unmarshal(latest.Libraries, &libraries); err != nil {
			return nil, fmt.Errorf("loader: 解析 LiteLoader libraries 失败: %w", err)
		}
	}
	liteloaderLib, err := json.Marshal(map[string]string{
		"name": "com.mumfrey:liteloader:" + latest.Version,
		"url":  "https://dl.liteloader.com/versions/",
	})
	if err != nil {
		return nil, fmt.Errorf("loader: 序列化 LiteLoader 库失败: %w", err)
	}
	libraries = append(libraries, liteloaderLib)
	releaseTime := entry.ReleaseTime
	if releaseTime == "" {
		releaseTime = time.Now().UTC().Format(time.RFC3339)
	}
	tweakClass := latest.TweakClass
	if tweakClass == "" {
		tweakClass = "com.mumfrey.liteloader.launch.LiteLoaderTweaker"
	}
	manifest := map[string]any{
		"id":                     entry.GameVersion + "-LiteLoader",
		"time":                   releaseTime,
		"releaseTime":            releaseTime,
		"type":                   "release",
		"arguments":              map[string]any{"game": []string{"--tweakClass", tweakClass}},
		"libraries":              libraries,
		"mainClass":              "net.minecraft.launchwrapper.Launch",
		"minimumLauncherVersion": 18,
		"inheritsFrom":           entry.GameVersion,
		"jar":                    entry.GameVersion,
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		return nil, fmt.Errorf("loader: 序列化 LiteLoader 清单失败: %w", err)
	}
	return data, nil
}
