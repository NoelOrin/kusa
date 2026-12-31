package modpack

import (
	"fmt"
	"strings"
)

// hmclManifest 是 HMCL modpack.json 的字段子集。
type hmclManifest struct {
	Name        string `json:"name"`
	GameVersion string `json:"gameVersion"`
	Author      string `json:"author"`
	Version     string `json:"version"`
	Description string `json:"description"`
}

// parseHMCL 解析 HMCL 的 modpack.json 与 minecraft/ 覆盖目录。
func parseHMCL(a *packArchive) (Manifest, error) {
	var raw hmclManifest
	if err := decodeEntry(a.entries["modpack.json"], &raw); err != nil {
		return Manifest{}, fmt.Errorf("%w: 解析 HMCL modpack.json 失败: %w", ErrInvalidPack, err)
	}
	if strings.TrimSpace(raw.GameVersion) == "" {
		return Manifest{}, fmt.Errorf("%w: HMCL 整合包缺少 gameVersion", ErrInvalidPack)
	}
	return Manifest{
		Format:      FormatHMCL,
		Name:        raw.Name,
		Version:     raw.Version,
		Author:      raw.Author,
		Description: raw.Description,
		MCVersion:   raw.GameVersion,
		Overrides:   a.collectOverrides(overrideRule{Prefix: "minecraft/"}),
	}, nil
}

// rawArchiveVersion 是标准压缩包内版本 json 的字段子集。
type rawArchiveVersion struct {
	ID           string `json:"id"`
	InheritsFrom string `json:"inheritsFrom"`
}

// parseArchive 解析标准版本压缩包：从 versions/<名称>/<名称>.json 读取版本信息，
// 其余游戏文件作为覆盖写入实例目录。
func parseArchive(a *packArchive) (Manifest, error) {
	var (
		versionFile string
		versionName string
	)
	for rel := range a.entries {
		if name, ok := isVersionJSONPath(rel); ok {
			versionFile, versionName = rel, name
			break
		}
	}
	if versionFile == "" {
		return Manifest{}, fmt.Errorf("%w: 标准压缩包缺少 versions/<名称>/<名称>.json", ErrInvalidPack)
	}
	var ver rawArchiveVersion
	if err := decodeEntry(a.entries[versionFile], &ver); err != nil {
		return Manifest{}, fmt.Errorf("%w: 解析版本 json 失败: %w", ErrInvalidPack, err)
	}
	mcVersion := ver.InheritsFrom
	if mcVersion == "" {
		mcVersion = ver.ID
	}
	if mcVersion == "" {
		mcVersion = versionName
	}
	loaderID, loaderVersion := detectLoaderFromID(ver.ID)

	rules := []overrideRule{{Prefix: ""}}
	hasMinecraft := false
	for rel := range a.entries {
		if strings.HasPrefix(rel, ".minecraft/") {
			hasMinecraft = true
			break
		}
	}
	if hasMinecraft {
		rules = []overrideRule{{Prefix: ".minecraft/"}}
	}
	return Manifest{
		Format:        FormatArchive,
		Name:          versionName,
		MCVersion:     mcVersion,
		LoaderID:      loaderID,
		LoaderVersion: loaderVersion,
		Overrides:     a.collectOverrides(rules...),
	}, nil
}

// detectLoaderFromID 从版本 id 中识别加载器与版本，如 1.20.1-forge-47.2.0。
func detectLoaderFromID(id string) (loaderID, loaderVersion string) {
	lower := strings.ToLower(id)
	for _, marker := range []struct {
		key string
		id  string
	}{
		{"-neoforge-", "neoforge"},
		{"-forge-", "forge"},
		{"-fabric-", "fabric"},
		{"-cleanroom-", "cleanroom"},
	} {
		if i := strings.Index(lower, marker.key); i >= 0 {
			version := id[i+len(marker.key):]
			if version != "" {
				return marker.id, version
			}
		}
	}
	return "", ""
}
