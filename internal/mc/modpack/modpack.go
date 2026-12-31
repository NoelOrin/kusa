// Package modpack 解析并安装六类 Minecraft 整合包。
//
// 本包只负责清单归一化、归档安全解包、安装编排与整合包导出；游戏版本安装与远程文件解析
// 通过 GameInstaller / FileResolver 由 app 注入，实例目录也由 app 传入。
package modpack

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/NoelOrin/kusa/internal/mc/install"
	dl "github.com/NoelOrin/kusa/internal/net"
)

var (
	// ErrUnsupportedFormat 表示无法识别整合包格式。
	ErrUnsupportedFormat = errors.New("modpack: 不支持的整合包格式")
	// ErrInvalidPack 表示清单、归档内容或断点状态无效。
	ErrInvalidPack = errors.New("modpack: 整合包内容无效")
	// ErrConflict 表示覆盖文件已存在且未允许覆盖。
	ErrConflict = errors.New("modpack: 覆盖文件已存在")
)

// Format 是整合包格式标识。
type Format string

const (
	// FormatArchive 是可直接解压的标准版本压缩包（versions/<名称>/<名称>.json）。
	FormatArchive Format = "archive"
	// FormatHMCL 是 HMCL 的 modpack.json + minecraft/ 格式。
	FormatHMCL Format = "hmcl"
	// FormatMultiMC 是 MultiMC 的 mmc-pack.json + instance.cfg 格式。
	FormatMultiMC Format = "multimc"
	// FormatCurseForge 是 CurseForge 的 manifest.json 格式。
	FormatCurseForge Format = "curseforge"
	// FormatModrinth 是 Modrinth 的 modrinth.index.json 格式。
	FormatModrinth Format = "modrinth"
	// FormatMCBBS 是 MCBBS 的 mcbbs.packmeta / manifest.json 格式。
	FormatMCBBS Format = "mcbbs"
)

// Manifest 是六种格式归一化后的整合包描述。
type Manifest struct {
	// Format 是原始格式。
	Format Format
	// Name 是整合包名称。
	Name string
	// Version 是整合包版本。
	Version string
	// Author 是作者。
	Author string
	// Description 是描述。
	Description string
	// MCVersion 是 Minecraft 纯版本串。
	MCVersion string
	// LoaderID 是加载器标识（forge/neoforge/fabric/optifine/cleanroom，空表示原版）。
	LoaderID string
	// LoaderVersion 是加载器版本。
	LoaderVersion string
	// Files 是需要下载到实例目录的远程文件。
	Files []FileEntry
	// Overrides 是需要从压缩包解出的覆盖文件。
	Overrides []Override
}

// FileEntry 是一个远程文件条目。
type FileEntry struct {
	// Path 是相对实例根目录的目标路径，如 mods/xxx.jar。
	Path string
	// URL 是直链；为空时需要经 FileResolver 解析。
	URL string
	// SHA1 是期望的 SHA-1 十六进制校验和；空表示不校验。
	SHA1 string
	// Size 是期望字节数；0 表示未知。
	Size int64
	// ProjectID 是 CurseForge 项目 id。
	ProjectID string
	// FileID 是 CurseForge 文件 id。
	FileID string
	// Env 是适用环境："client"、"server"，空表示通用。
	Env string
}

// Override 是一个覆盖文件映射。
type Override struct {
	// Source 是压缩包内条目路径。
	Source string
	// Dest 是实例根目录内相对路径。
	Dest string
}

// GameInstaller 由 app 注入 mc/install 实现，安装指定游戏版本与加载器。
type GameInstaller interface {
	// InstallVersion 安装版本；onProgress 可能被并发调用。
	InstallVersion(ctx context.Context, versionID, loaderID, loaderVersion string, onProgress func(install.Progress)) error
}

// FileResolver 由 app 注入 mc/comp 实现，把平台项目/文件 id 映射为下载地址与校验和。
type FileResolver interface {
	// ResolveFile 返回下载地址与 SHA-1（未知时为空）。
	ResolveFile(ctx context.Context, projectID, fileID string) (url, sha1 string, err error)
}

// Progress 是安装进度快照。
type Progress struct {
	// Step 是当前步骤："version"、"download"、"overrides"。
	Step string
	// Done 是已完成数量。
	Done int
	// Total 是总数量。
	Total int
	// Name 是当前处理项名称。
	Name string
}

// Options 是安装选项。
type Options struct {
	// InstanceDir 是隔离实例目录，由 app 依据 instance.LayoutFor 计算后传入。
	InstanceDir string
	// Overwrite 为 true 时允许覆盖已存在的覆盖文件。
	Overwrite bool
	// Env 是目标环境 "client" 或 "server"（空按 client 处理）。
	Env string
	// Installer 安装游戏版本与加载器。
	Installer GameInstaller
	// Resolver 解析平台文件下载地址。
	Resolver FileResolver
	// Downloader 执行远程文件下载。
	Downloader *dl.Downloader
	// OnProgress 是进度回调，由本包串行调用。
	OnProgress func(Progress)
}

// Install 执行完整导入：版本/加载器安装、远程文件下载与 overrides 解包。
//
// 已完成的步骤依据实例目录内的 .modpack-state.json 跳过；清单变化时返回
// ErrInvalidPack。失败时保留已完成文件，重跑可续装。
func Install(ctx context.Context, archive string, m Manifest, opts Options) error {
	return installPack(ctx, archive, m, opts)
}

// OverridePath 计算覆盖目标的绝对路径，并拒绝路径穿越与绝对路径。
func OverridePath(instanceDir, rel string) (string, error) {
	if strings.TrimSpace(instanceDir) == "" {
		return "", fmt.Errorf("modpack: 实例目录为空")
	}
	clean, err := cleanRelPath(rel)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidPack, err)
	}
	base, err := filepath.Abs(instanceDir)
	if err != nil {
		return "", fmt.Errorf("modpack: 解析实例目录失败: %w", err)
	}
	target := filepath.Join(base, filepath.FromSlash(clean))
	relCheck, err := filepath.Rel(base, target)
	if err != nil {
		return "", fmt.Errorf("modpack: 计算覆盖路径失败: %w", err)
	}
	if relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: 覆盖路径越界 %q", ErrInvalidPack, rel)
	}
	return target, nil
}

// cleanRelPath 规范化相对实例根目录的路径并拒绝越界写法。
func cleanRelPath(rel string) (string, error) {
	if rel == "" {
		return "", fmt.Errorf("路径为空")
	}
	if strings.ContainsRune(rel, 0) {
		return "", fmt.Errorf("路径包含空字符")
	}
	s := strings.ReplaceAll(rel, "\\", "/")
	if strings.HasPrefix(s, "/") || len(s) >= 2 && s[1] == ':' {
		return "", fmt.Errorf("路径必须是相对路径: %q", rel)
	}
	clean := path.Clean(s)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("路径越界: %q", rel)
	}
	return clean, nil
}
