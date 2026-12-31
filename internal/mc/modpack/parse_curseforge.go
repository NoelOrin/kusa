package modpack

import (
	"encoding/json"
	"fmt"
	"strings"
)

// cfManifest 是 CurseForge manifest.json 的字段子集。
type cfManifest struct {
	Minecraft struct {
		Version    string `json:"version"`
		ModLoaders []struct {
			ID      string `json:"id"`
			Primary bool   `json:"primary"`
		} `json:"modLoaders"`
	} `json:"minecraft"`
	Name        string           `json:"name"`
	Version     string           `json:"version"`
	Author      string           `json:"author"`
	Description string           `json:"description"`
	Overrides   string           `json:"overrides"`
	Files       []cfManifestFile `json:"files"`
}

// cfManifestFile 是 CurseForge 文件条目。
type cfManifestFile struct {
	ProjectID json.RawMessage `json:"projectID"`
	FileID    json.RawMessage `json:"fileID"`
	Required  *bool           `json:"required"`
}

// idString 把数字或字符串形式的 id 归一为字符串。
func idString(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return ""
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// parseCurseForge 解析 CurseForge manifest.json 并收集 projectID/fileID 条目。
func parseCurseForge(a *packArchive, data []byte) (Manifest, error) {
	var raw cfManifest
	if err := json.Unmarshal(data, &raw); err != nil {
		return Manifest{}, fmt.Errorf("%w: 解析 CurseForge manifest.json 失败: %w", ErrInvalidPack, err)
	}
	if strings.TrimSpace(raw.Minecraft.Version) == "" {
		return Manifest{}, fmt.Errorf("%w: CurseForge 整合包缺少 Minecraft 版本", ErrInvalidPack)
	}
	m := Manifest{
		Format:      FormatCurseForge,
		Name:        raw.Name,
		Version:     raw.Version,
		Author:      raw.Author,
		Description: raw.Description,
		MCVersion:   raw.Minecraft.Version,
	}
	for _, ml := range raw.Minecraft.ModLoaders {
		id := strings.ToLower(ml.ID)
		switch {
		case strings.HasPrefix(id, "forge-"):
			if strings.Contains(id, "recommended") {
				return Manifest{}, fmt.Errorf("%w: 不支持旧版 recommended 加载器标识 %q", ErrInvalidPack, ml.ID)
			}
			m.LoaderID = "forge"
			m.LoaderVersion = ml.ID[len("forge-"):]
		case strings.HasPrefix(id, "neoforge-"):
			m.LoaderID = "neoforge"
			m.LoaderVersion = ml.ID[len("neoforge-"):]
		case strings.HasPrefix(id, "fabric-"):
			m.LoaderID = "fabric"
			m.LoaderVersion = ml.ID[len("fabric-"):]
		case strings.HasPrefix(id, "quilt-"):
			return Manifest{}, fmt.Errorf("%w: 不支持 Quilt 加载器", ErrInvalidPack)
		}
	}
	for _, f := range raw.Files {
		projectID := idString(f.ProjectID)
		fileID := idString(f.FileID)
		if projectID == "" || fileID == "" {
			return Manifest{}, fmt.Errorf("%w: CurseForge 文件条目缺少 projectID/fileID", ErrInvalidPack)
		}
		m.Files = append(m.Files, FileEntry{
			Path:      "mods/" + projectID + "-" + fileID + ".jar",
			ProjectID: projectID,
			FileID:    fileID,
		})
	}
	if raw.Overrides != "" {
		prefix := raw.Overrides
		if prefix == "." || prefix == "./" {
			prefix = ""
		} else {
			prefix = strings.TrimPrefix(prefix, "./")
			prefix = strings.TrimSuffix(prefix, "/") + "/"
		}
		m.Overrides = a.collectOverrides(overrideRule{Prefix: prefix})
	}
	return m, nil
}
