package comp

import (
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/NoelOrin/kusa/internal/net"
)

// Source 是资源站标识。
type Source string

const (
	// Modrinth 是 Modrinth 资源站。
	Modrinth Source = "modrinth"
	// CurseForge 是 CurseForge 资源站。
	CurseForge Source = "curseforge"
)

// Valid 报告来源是否为已知资源站。
func (s Source) Valid() bool {
	return s == Modrinth || s == CurseForge
}

// ProjectType 是跨站统一的资源项目类型。
type ProjectType string

const (
	// Mod 是模组。
	Mod ProjectType = "mod"
	// Modpack 是整合包。
	Modpack ProjectType = "modpack"
	// ResourcePack 是资源包。
	ResourcePack ProjectType = "resourcepack"
	// Shader 是光影包。
	Shader ProjectType = "shader"
	// DataPack 是数据包。
	DataPack ProjectType = "datapack"
	// World 是世界存档。
	World ProjectType = "world"
)

// Valid 报告项目类型是否已知。
func (p ProjectType) Valid() bool {
	switch p {
	case Mod, Modpack, ResourcePack, Shader, DataPack, World:
		return true
	}
	return false
}

// ReleaseType 是文件发布通道，数值与 CurseForge releaseType 对齐。
type ReleaseType int

const (
	// Release 是正式版。
	Release ReleaseType = 1
	// Beta 是测试版。
	Beta ReleaseType = 2
	// Alpha 是早期测试版。
	Alpha ReleaseType = 3
)

// Valid 报告发布类型是否合法。
func (r ReleaseType) Valid() bool {
	return r == Release || r == Beta || r == Alpha
}

// DependencyType 是跨站统一的依赖关系类型。
type DependencyType string

const (
	// DepRequired 是必需依赖。
	DepRequired DependencyType = "required"
	// DepOptional 是可选依赖。
	DepOptional DependencyType = "optional"
	// DepIncompatible 是不兼容依赖。
	DepIncompatible DependencyType = "incompatible"
	// DepEmbedded 是内嵌依赖。
	DepEmbedded DependencyType = "embedded"
)

// Project 是跨站统一的资源项目摘要。
type Project struct {
	Source Source `json:"source"`
	ID     string `json:"id"`
	// Type 是资源项目类型；旧缓存可能为空。
	Type       ProjectType `json:"type,omitempty"`
	Slug       string      `json:"slug"`
	Title      string      `json:"title"`
	Summary    string      `json:"summary"`
	IconURL    string      `json:"iconUrl,omitempty"`
	Categories []string    `json:"categories,omitempty"`
	Downloads  int64       `json:"downloads"`
	UpdatedAt  time.Time   `json:"updatedAt"`
}

// Dependency 是某个文件对其他资源项目的依赖引用。
type Dependency struct {
	Source    Source `json:"source"`
	ProjectID string `json:"projectId"`
	// FileID 是精确文件标识：CurseForge 为文件数字 id，Modrinth 为 version id。
	FileID string         `json:"fileId,omitempty"`
	Type   DependencyType `json:"type"`
}

// File 是项目某个可下载版本文件及其校验信息。
type File struct {
	Source       Source       `json:"source"`
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Version      string       `json:"version"`
	URL          string       `json:"url"`
	SHA1         string       `json:"sha1,omitempty"`
	SHA512       string       `json:"sha512,omitempty"`
	Murmur2      string       `json:"murmur2,omitempty"`
	Size         int64        `json:"size"`
	GameVersions []string     `json:"gameVersions,omitempty"`
	Loaders      []string     `json:"loaders,omitempty"`
	ReleaseType  ReleaseType  `json:"releaseType"`
	Dependencies []Dependency `json:"dependencies,omitempty"`
	PublishedAt  time.Time    `json:"publishedAt"`
}

// Validate 检查文件元数据是否可安全用于下载与依赖解析。
func (f File) Validate() error {
	if f.URL == "" {
		return fmt.Errorf("comp: 文件 %q 缺少下载地址: %w", f.ID, ErrInvalid)
	}
	u, err := url.Parse(f.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("comp: 文件 %q 下载地址 %q 非法: %w", f.ID, f.URL, ErrInvalid)
	}
	if f.Size < 0 {
		return fmt.Errorf("comp: 文件 %q 大小 %d 非法: %w", f.ID, f.Size, ErrInvalid)
	}
	if f.Name == "" || f.Name == "." || f.Name == ".." || filepath.Base(f.Name) != f.Name || strings.ContainsAny(f.Name, "/\\") {
		return fmt.Errorf("comp: 文件 %q 名称 %q 非法: %w", f.ID, f.Name, ErrInvalid)
	}
	if f.ReleaseType != 0 && !f.ReleaseType.Valid() {
		return fmt.Errorf("comp: 文件 %q 发布类型 %d 非法: %w", f.ID, f.ReleaseType, ErrInvalid)
	}
	return nil
}

// Query 是统一的项目检索条件。
type Query struct {
	Source      Source
	Search      string
	ProjectType ProjectType
	GameVersion string
	Loader      string
	Categories  []string
	Sort        string
	Page        int
	PageSize    int
}

// SearchResult 是分页检索结果。
type SearchResult struct {
	Projects []Project
	Total    int
	Page     int
	Size     int
}

// FileFilter 是版本文件过滤条件；ReleaseType 为 0 表示不限。
type FileFilter struct {
	GameVersion string
	Loader      string
	ReleaseType ReleaseType
}

// FilterFiles 按游戏版本、加载器与发布类型过滤文件，不修改入参。
func FilterFiles(files []File, f FileFilter) []File {
	out := make([]File, 0, len(files))
	for _, file := range files {
		if f.GameVersion != "" && !slices.Contains(file.GameVersions, f.GameVersion) {
			continue
		}
		if f.Loader != "" && !containsFold(file.Loaders, f.Loader) {
			continue
		}
		if f.ReleaseType != 0 && file.ReleaseType != f.ReleaseType {
			continue
		}
		out = append(out, file)
	}
	return out
}

// containsFold 以大小写不敏感方式判断切片是否包含目标值。
func containsFold(values []string, target string) bool {
	for _, v := range values {
		if strings.EqualFold(v, target) {
			return true
		}
	}
	return false
}

// LinkRef 是从分享链接解析出的项目/文件引用。
type LinkRef struct {
	Source      Source
	ProjectType ProjectType
	ProjectID   string
	Slug        string
	FileID      string
}

// Favorite 是一条收藏记录。
type Favorite struct {
	Source    Source    `json:"source"`
	ProjectID string    `json:"projectId"`
	AddedAt   time.Time `json:"addedAt"`
	// Group 是收藏分组名；空表示默认分组。
	Group string `json:"group,omitempty"`
}

// WarningOptionalSkipped 表示可选依赖未包含在安装计划中。
const WarningOptionalSkipped = "comp.optionalDependencySkipped"

// Warning 是结构化警告，文案由 ui/i18n 按 Code 与 Args 渲染。
type Warning struct {
	Code string   `json:"code"`
	Args []string `json:"args,omitempty"`
}

// DepOptions 控制依赖解析。
type DepOptions struct {
	GameVersion string
	Loader      string
	// Installed 是已安装文件集合，按 SHA1/SHA512/Murmur2 去重。
	Installed       []File
	IncludeOptional bool
}

// LocalModFile 是本地模组文件的校验信息，用于匹配资源站版本。
type LocalModFile struct {
	FileName string
	SHA1     string
	Murmur2  string
}

// ModUpdate 是一次模组更新检查的结果。
type ModUpdate struct {
	FileName         string
	Source           Source
	ProjectID        string
	ProjectTitle     string
	InstalledVersion string
	LatestVersion    string
	LatestFileID     string
	LatestURL        string
	LatestSHA1       string
	LatestSize       int64
	HasUpdate        bool
}

// InstallPlan 是依赖解析产出的下载计划。
type InstallPlan struct {
	Files    []File
	Tasks    []net.Task
	Warnings []Warning
}

// Downloaded 是下载完成后的文件与落盘路径。
type Downloaded struct {
	File File
	Path string
}
