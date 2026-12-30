package comp

import (
	"fmt"
	"net/url"
	"strings"
)

// ParseLink 解析 Modrinth 与 CurseForge 的项目/文件分享链接。
// 无法识别或非法的链接返回 ErrNotFound。
func (c *Client) ParseLink(raw string) (LinkRef, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return LinkRef{}, fmt.Errorf("comp: 链接 %q 无法解析: %w", raw, ErrNotFound)
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	segments := nonEmptySegments(u.Path)
	switch host {
	case "modrinth.com":
		return parseModrinthLink(segments, raw)
	case "curseforge.com":
		return parseCurseForgeLink(segments, raw)
	}
	return LinkRef{}, fmt.Errorf("comp: 不支持的链接 %q: %w", raw, ErrNotFound)
}

// nonEmptySegments 拆分路径并丢弃空段（含尾部斜杠）。
func nonEmptySegments(path string) []string {
	parts := strings.Split(path, "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseModrinthLink 解析 modrinth.com 链接。
func parseModrinthLink(segments []string, raw string) (LinkRef, error) {
	if len(segments) < 2 {
		return LinkRef{}, fmt.Errorf("comp: Modrinth 链接 %q 缺少项目路径: %w", raw, ErrNotFound)
	}
	switch segments[0] {
	case "project":
		if len(segments) != 2 {
			return LinkRef{}, fmt.Errorf("comp: Modrinth 项目链接 %q 非法: %w", raw, ErrNotFound)
		}
		return LinkRef{Source: Modrinth, ProjectType: Mod, ProjectID: segments[1]}, nil
	case "mod", "modpack", "resourcepack", "shader", "datapack":
		ref := LinkRef{Source: Modrinth, ProjectType: modrinthProjectType(segments[0]), Slug: segments[1]}
		switch {
		case len(segments) == 2:
			return ref, nil
		case len(segments) == 4 && segments[2] == "version":
			ref.FileID = segments[3]
			return ref, nil
		}
	}
	return LinkRef{}, fmt.Errorf("comp: Modrinth 链接 %q 非法: %w", raw, ErrNotFound)
}

// modrinthProjectType 将 Modrinth 路径段映射为项目类型。
func modrinthProjectType(segment string) ProjectType {
	switch segment {
	case "mod":
		return Mod
	case "modpack":
		return Modpack
	case "resourcepack":
		return ResourcePack
	case "shader":
		return Shader
	case "datapack":
		return DataPack
	}
	return ""
}

// parseCurseForgeLink 解析 curseforge.com 链接。
func parseCurseForgeLink(segments []string, raw string) (LinkRef, error) {
	if len(segments) == 2 && segments[0] == "projects" {
		if !allDigits(segments[1]) {
			return LinkRef{}, fmt.Errorf("comp: CurseForge 项目 id %q 非法: %w", segments[1], ErrNotFound)
		}
		return LinkRef{Source: CurseForge, ProjectType: Mod, ProjectID: segments[1]}, nil
	}
	if len(segments) < 3 || segments[0] != "minecraft" {
		return LinkRef{}, fmt.Errorf("comp: CurseForge 链接 %q 非法: %w", raw, ErrNotFound)
	}
	projectType, ok := curseForgeLinkType(segments[1])
	if !ok {
		return LinkRef{}, fmt.Errorf("comp: CurseForge 链接类型 %q 非法: %w", segments[1], ErrNotFound)
	}
	ref := LinkRef{Source: CurseForge, ProjectType: projectType, Slug: segments[2]}
	switch {
	case len(segments) == 3:
		return ref, nil
	case len(segments) == 5 && segments[3] == "files" && allDigits(segments[4]):
		ref.FileID = segments[4]
		return ref, nil
	}
	return LinkRef{}, fmt.Errorf("comp: CurseForge 链接 %q 非法: %w", raw, ErrNotFound)
}

// curseForgeLinkType 将 CurseForge 路径段映射为项目类型。
func curseForgeLinkType(segment string) (ProjectType, bool) {
	switch segment {
	case "mc-mods":
		return Mod, true
	case "modpacks":
		return Modpack, true
	case "texture-packs", "resource-packs":
		return ResourcePack, true
	case "shaders":
		return Shader, true
	case "data-packs":
		return DataPack, true
	case "worlds":
		return World, true
	}
	return "", false
}

// allDigits 报告字符串是否为非空纯数字。
func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
