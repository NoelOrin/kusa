package modpack

import (
	"fmt"
	"strings"
)

// mcbbsManifest 是 mcbbs.packmeta / manifest.json 的字段子集。
type mcbbsManifest struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Author      string `json:"author"`
	Description string `json:"description"`
	Addons      []struct {
		ID      string `json:"id"`
		Version string `json:"version"`
	} `json:"addons"`
	LaunchInfo struct {
		JavaArgument   any `json:"javaArgument"`
		LaunchArgument any `json:"launchArgument"`
	} `json:"launchInfo"`
}

// parseMCBBS 解析 MCBBS 整合包清单；usePackmeta 为 false 时读取 manifest.json。
func parseMCBBS(a *packArchive, usePackmeta bool) (Manifest, error) {
	name := "manifest.json"
	if usePackmeta {
		name = "mcbbs.packmeta"
	}
	entry := a.entries[name]
	if entry == nil {
		return Manifest{}, fmt.Errorf("%w: 缺少 %s", ErrInvalidPack, name)
	}
	var raw mcbbsManifest
	if err := decodeEntry(entry, &raw); err != nil {
		return Manifest{}, fmt.Errorf("%w: 解析 %s 失败: %w", ErrInvalidPack, name, err)
	}
	if len(raw.Addons) == 0 {
		return Manifest{}, fmt.Errorf("%w: MCBBS 整合包缺少 addons", ErrInvalidPack)
	}
	m := Manifest{
		Format:      FormatMCBBS,
		Name:        raw.Name,
		Version:     raw.Version,
		Author:      raw.Author,
		Description: raw.Description,
	}
	optifine := ""
	for _, addon := range raw.Addons {
		switch strings.ToLower(addon.ID) {
		case "game":
			m.MCVersion = addon.Version
		case "forge":
			m.LoaderID, m.LoaderVersion = "forge", addon.Version
		case "neoforge", "neo-forge":
			m.LoaderID, m.LoaderVersion = "neoforge", addon.Version
		case "fabric":
			m.LoaderID, m.LoaderVersion = "fabric", addon.Version
		case "cleanroom":
			m.LoaderID, m.LoaderVersion = "cleanroom", addon.Version
		case "optifine":
			optifine = addon.Version
		case "quilt":
			return Manifest{}, fmt.Errorf("%w: 不支持 Quilt 加载器", ErrInvalidPack)
		}
	}
	if m.MCVersion == "" {
		return Manifest{}, fmt.Errorf("%w: MCBBS 整合包缺少 game 版本", ErrInvalidPack)
	}
	if m.LoaderID == "" && optifine != "" {
		m.LoaderID, m.LoaderVersion = "optifine", optifine
	}
	m.Overrides = a.collectOverrides(overrideRule{Prefix: "overrides/"})
	return m, nil
}
