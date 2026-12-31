package modpack

import (
	"fmt"
	"strings"
)

// Validate 校验清单自洽性、加载器字段、重复文件路径与覆盖路径安全。
func Validate(m Manifest) error {
	switch m.Format {
	case FormatArchive, FormatHMCL, FormatMultiMC, FormatCurseForge, FormatModrinth, FormatMCBBS:
	default:
		return fmt.Errorf("%w: 未知格式 %q", ErrUnsupportedFormat, m.Format)
	}
	if strings.TrimSpace(m.Name) == "" {
		return fmt.Errorf("%w: 缺少整合包名称", ErrInvalidPack)
	}
	if strings.TrimSpace(m.MCVersion) == "" {
		return fmt.Errorf("%w: 缺少 Minecraft 版本", ErrInvalidPack)
	}
	switch m.LoaderID {
	case "", "forge", "neoforge", "fabric", "optifine", "cleanroom":
	default:
		return fmt.Errorf("%w: 不支持的加载器 %q", ErrInvalidPack, m.LoaderID)
	}
	if m.LoaderID != "" && strings.TrimSpace(m.LoaderVersion) == "" {
		return fmt.Errorf("%w: 加载器 %s 缺少版本", ErrInvalidPack, m.LoaderID)
	}

	files := make(map[string]bool, len(m.Files))
	for _, f := range m.Files {
		clean, err := cleanRelPath(f.Path)
		if err != nil {
			return fmt.Errorf("%w: 文件路径 %q 无效: %w", ErrInvalidPack, f.Path, err)
		}
		if files[clean] {
			return fmt.Errorf("%w: 重复文件路径 %q", ErrInvalidPack, clean)
		}
		files[clean] = true
		if f.Env != "" && f.Env != "client" && f.Env != "server" {
			return fmt.Errorf("%w: 文件 %q 的环境 %q 无效", ErrInvalidPack, f.Path, f.Env)
		}
		if f.URL == "" && (f.ProjectID == "" || f.FileID == "") {
			return fmt.Errorf("%w: 文件 %q 缺少下载地址或项目/文件 id", ErrInvalidPack, f.Path)
		}
		if f.Size < 0 {
			return fmt.Errorf("%w: 文件 %q 大小无效: %d", ErrInvalidPack, f.Path, f.Size)
		}
	}

	overrides := make(map[string]bool, len(m.Overrides))
	for _, o := range m.Overrides {
		if _, err := cleanRelPath(o.Source); err != nil {
			return fmt.Errorf("%w: 覆盖源 %q 无效: %w", ErrInvalidPack, o.Source, err)
		}
		clean, err := cleanRelPath(o.Dest)
		if err != nil {
			return fmt.Errorf("%w: 覆盖目标 %q 无效: %w", ErrInvalidPack, o.Dest, err)
		}
		if overrides[clean] {
			return fmt.Errorf("%w: 重复覆盖目标 %q", ErrInvalidPack, clean)
		}
		overrides[clean] = true
	}
	return nil
}
