package modpack

import (
	"fmt"
	"sort"
	"strings"
)

// modrinthManifest 是 modrinth.index.json 的字段子集。
type modrinthManifest struct {
	VersionID string `json:"versionId"`
	Name      string `json:"name"`
	Summary   string `json:"summary"`
	Files     []struct {
		Path      string            `json:"path"`
		Hashes    map[string]string `json:"hashes"`
		FileSize  int64             `json:"fileSize"`
		Downloads []string          `json:"downloads"`
		Env       *struct {
			Client string `json:"client"`
			Server string `json:"server"`
		} `json:"env"`
	} `json:"files"`
	Dependencies map[string]any `json:"dependencies"`
}

// parseModrinth 解析 modrinth.index.json，并按 env 标注文件适用环境。
func parseModrinth(a *packArchive) (Manifest, error) {
	var raw modrinthManifest
	if err := decodeEntry(a.entries["modrinth.index.json"], &raw); err != nil {
		return Manifest{}, fmt.Errorf("%w: 解析 modrinth.index.json 失败: %w", ErrInvalidPack, err)
	}
	m := Manifest{
		Format:      FormatModrinth,
		Name:        raw.Name,
		Version:     raw.VersionID,
		Description: raw.Summary,
	}

	keys := make([]string, 0, len(raw.Dependencies))
	for k := range raw.Dependencies {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value, _ := raw.Dependencies[key].(string)
		switch strings.ToLower(key) {
		case "minecraft":
			m.MCVersion = value
		case "forge":
			m.LoaderID, m.LoaderVersion = "forge", value
		case "neoforge", "neo-forge":
			m.LoaderID, m.LoaderVersion = "neoforge", value
		case "fabric-loader":
			m.LoaderID, m.LoaderVersion = "fabric", value
		case "quilt-loader":
			return Manifest{}, fmt.Errorf("%w: 不支持 Quilt 加载器", ErrInvalidPack)
		}
	}
	if strings.TrimSpace(m.MCVersion) == "" {
		return Manifest{}, fmt.Errorf("%w: Modrinth 整合包缺少 Minecraft 版本", ErrInvalidPack)
	}

	for _, f := range raw.Files {
		env := ""
		if f.Env != nil {
			clientUnsupported := f.Env.Client == "unsupported"
			serverUnsupported := f.Env.Server == "unsupported"
			if clientUnsupported && serverUnsupported {
				continue
			}
			if clientUnsupported {
				env = "server"
			} else if serverUnsupported {
				env = "client"
			}
		}
		url := ""
		if len(f.Downloads) > 0 {
			url = f.Downloads[0]
		}
		m.Files = append(m.Files, FileEntry{
			Path: f.Path,
			URL:  url,
			SHA1: f.Hashes["sha1"],
			Size: f.FileSize,
			Env:  env,
		})
	}
	m.Overrides = a.collectOverrides(
		overrideRule{Prefix: "overrides/"},
		overrideRule{Prefix: "client-overrides/"},
	)
	return m, nil
}
