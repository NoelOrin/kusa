package loader

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var neoForgeVersionRe = regexp.MustCompile(`(?i)^(1\.20\.1-)?\d+\.[^.]+\.[0-9]+(\.[0-9]+)?(-(beta|alpha)(\.[0-9]+)?)?(\+snapshot-[0-9]+)?(\+pre-[0-9]+)?$`)

// neoForgeInfo 是 NeoForge 版本名的解析结果。
type neoForgeInfo struct {
	apiName     string
	versionName string
	inherit     string
	packageName string
	sortKey     [4]int
	beta        bool
}

// neoForgeResolver 处理 NeoForge（含 1.20.1 的 forge 包）的版本列表与安装器。
type neoForgeResolver struct {
	env
}

// Kind 返回解析器对应的加载器类型。
func (r *neoForgeResolver) Kind() Kind { return NeoForge }

// parseNeoForgeInfo 解析原始 API 版本名。
func parseNeoForgeInfo(apiName string) neoForgeInfo {
	info := neoForgeInfo{
		apiName:     apiName,
		packageName: "neoforge",
		beta:        strings.Contains(apiName, "beta") || strings.Contains(apiName, "alpha"),
	}
	switch {
	case strings.Contains(apiName, "1.20.1"):
		info.versionName = strings.ReplaceAll(apiName, "1.20.1-", "")
		info.inherit = "1.20.1"
		parts := parseVersionParts(info.versionName)
		info.sortKey = [4]int{19, parts[0], parts[1], parts[2]}
		info.packageName = "forge"
	case strings.HasPrefix(apiName, "0."):
		info.versionName = apiName
		segments := strings.Split(strings.SplitN(apiName, "-", 2)[0], ".")
		if len(segments) >= 2 {
			info.inherit = segments[1]
		}
		last := 0
		if len(segments) > 0 {
			last = parseVersionParts(segments[len(segments)-1])[0]
		}
		info.sortKey = [4]int{0, 0, last, 0}
		info.packageName = "forge"
	default:
		info.versionName = apiName
		base := strings.SplitN(apiName, "-", 2)[0]
		parts := parseVersionParts(base)
		if parts[0] >= 24 {
			info.inherit = fmt.Sprintf("%d.%d", parts[0], parts[1])
			if parts[2] > 0 {
				info.inherit += fmt.Sprintf(".%d", parts[2])
			}
		} else {
			info.inherit = fmt.Sprintf("1.%d", parts[0])
			if parts[1] > 0 {
				info.inherit += fmt.Sprintf(".%d", parts[1])
			}
		}
		if strings.Contains(info.versionName, "+") {
			info.inherit += "-" + strings.SplitN(info.versionName, "+", 2)[1]
		}
		info.sortKey = parts
	}
	return info
}

// neoForgeInstallerURLs 返回 NeoForge 安装器在官方源与 BMCLAPI 的地址。
func neoForgeInstallerURLs(info neoForgeInfo) (string, string) {
	base := fmt.Sprintf("https://maven.neoforged.net/releases/net/neoforged/%s/%s/%s-%s", info.packageName, info.apiName, info.packageName, info.apiName)
	mirrorBase := strings.Replace(base, "maven.neoforged.net/releases", "bmclapi2.bangbang93.com/maven", 1)
	return base + "-installer.jar", mirrorBase + "-installer.jar"
}

// Versions 获取指定游戏版本的 NeoForge 列表。
func (r *neoForgeResolver) Versions(ctx context.Context, gameVersion string) ([]Entry, error) {
	if strings.TrimSpace(gameVersion) == "" {
		return nil, fmt.Errorf("loader: NeoForge 需要游戏版本")
	}
	official := []string{
		"https://maven.neoforged.net/api/maven/versions/releases/net/neoforged/neoforge",
		"https://maven.neoforged.net/api/maven/versions/releases/net/neoforged/forge",
	}
	mirror := []string{
		"https://bmclapi2.bangbang93.com/neoforge/meta/api/maven/details/releases/net/neoforged/neoforge",
		"https://bmclapi2.bangbang93.com/neoforge/meta/api/maven/details/releases/net/neoforged/forge",
	}
	datas, fromOfficial, err := r.fetchGroups(ctx, official, mirror)
	if err != nil {
		return nil, fmt.Errorf("loader: 获取 NeoForge 版本列表失败: %w", err)
	}
	var names []string
	for _, data := range datas {
		if fromOfficial {
			var payload struct {
				Versions []string `json:"versions"`
			}
			if err := json.Unmarshal(data, &payload); err != nil {
				return nil, fmt.Errorf("loader: 解析 NeoForge 版本列表失败: %w", err)
			}
			names = append(names, payload.Versions...)
		} else {
			var payload struct {
				Files []struct {
					Name string `json:"name"`
				} `json:"files"`
			}
			if err := json.Unmarshal(data, &payload); err != nil {
				return nil, fmt.Errorf("loader: 解析 NeoForge 版本列表失败: %w", err)
			}
			for _, file := range payload.Files {
				names = append(names, file.Name)
			}
		}
	}
	seen := make(map[string]bool, len(names))
	infos := make([]neoForgeInfo, 0, len(names))
	for _, name := range names {
		if name == "47.1.82" || !neoForgeVersionRe.MatchString(name) {
			continue
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		infos = append(infos, parseNeoForgeInfo(name))
	}
	filtered := infos[:0]
	for _, info := range infos {
		if info.inherit == gameVersion {
			filtered = append(filtered, info)
		}
	}
	infos = filtered
	if len(infos) == 0 {
		return nil, fmt.Errorf("loader: NeoForge %s 没有可用版本: %w", gameVersion, ErrNotFound)
	}
	sort.SliceStable(infos, func(i, j int) bool {
		for k := range infos[i].sortKey {
			if infos[i].sortKey[k] != infos[j].sortKey[k] {
				return infos[i].sortKey[k] > infos[j].sortKey[k]
			}
		}
		return infos[i].apiName > infos[j].apiName
	})
	entries := make([]Entry, 0, len(infos))
	for _, info := range infos {
		releaseType := "stable"
		if info.beta {
			releaseType = "beta"
		}
		officialURL, mirrorURL := neoForgeInstallerURLs(info)
		primary, _ := chooseSource(r.preferMojang, officialURL, mirrorURL)
		entries = append(entries, Entry{
			Kind:            NeoForge,
			GameVersion:     info.inherit,
			Version:         info.versionName,
			ReleaseType:     releaseType,
			URL:             primary,
			InstallerJarURL: primary,
			APIName:         info.apiName,
			PackageName:     info.packageName,
		})
	}
	return entries, nil
}

// Resolve 生成 NeoForge 安装器产物与安装步骤。
func (r *neoForgeResolver) Resolve(ctx context.Context, spec Spec, opts ResolveOptions) (Profile, error) {
	if err := spec.Validate(); err != nil {
		return Profile{}, err
	}
	if spec.Kind != NeoForge {
		return Profile{}, fmt.Errorf("loader: NeoForge 解析器不能处理 %s: %w", spec.Kind, ErrUnsupported)
	}
	entries, err := r.Versions(ctx, spec.GameVersion)
	if err != nil {
		return Profile{}, err
	}
	loaderVersion := spec.LoaderVersion
	if loaderVersion == "" {
		loaderVersion = selectDefaultEntry(entries).Version
	}
	var target *Entry
	for i := range entries {
		apiName := entries[i].APIName
		if entries[i].Version == loaderVersion || apiName == loaderVersion ||
			strings.TrimPrefix(loaderVersion, "1.20.1-") == entries[i].Version {
			target = &entries[i]
			break
		}
	}
	if target == nil {
		return Profile{}, fmt.Errorf("loader: NeoForge %s 未找到版本 %s: %w", spec.GameVersion, loaderVersion, ErrNotFound)
	}
	if strings.TrimSpace(opts.GameDir) == "" || strings.TrimSpace(opts.CacheDir) == "" {
		return Profile{}, fmt.Errorf("loader: NeoForge 安装器需要 GameDir 与 CacheDir")
	}
	info := parseNeoForgeInfo(target.APIName)
	officialURL, mirrorURL := neoForgeInstallerURLs(info)
	primary, mirrors := chooseSource(r.preferMojang, officialURL, mirrorURL)
	artifact := Artifact{
		URL:     primary,
		Mirrors: mirrors,
		Dest:    installerDest(opts.CacheDir, fmt.Sprintf("neoforge-%s-installer.jar", safeName(info.apiName))),
	}
	resolved := spec
	resolved.LoaderVersion = target.Version
	id := resolved.VersionID()
	step := InstallerStep{
		Jar:            artifact,
		Args:           []string{"--installClient", opts.GameDir},
		WorkDir:        opts.GameDir,
		ExpectManifest: versionsManifestPath(opts.GameDir, id),
	}
	return Profile{
		Kind:          NeoForge,
		VersionID:     id,
		GameVersion:   spec.GameVersion,
		LoaderVersion: target.Version,
		Artifacts:     []Artifact{artifact},
		Steps:         []InstallerStep{step},
	}, nil
}
