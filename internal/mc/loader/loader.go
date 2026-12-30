// Package loader 处理 Minecraft 模组加载器（Fabric / Forge / NeoForge 等）。
//
// 加载器的本质是「一个带 inheritsFrom 的版本清单」：装上它就是在原版之上
// 叠一层 jar 与参数。因此本包只负责两件事：构造加载器的版本清单地址、
// 识别版本 id 属于哪个加载器，以及按各加载器官方 API 生成安装所需的
// Profile（版本清单 JSON 或官方安装器步骤）。
//
// 边界：本包不 import mc/version、mc/install 与 net，下载由调用方注入
// Fetcher，Profile 由 install 消费。
package loader

import (
	"fmt"
	"strings"
)

// Kind 是加载器类型。
type Kind string

const (
	// Vanilla 表示未加载任何加载器。
	Vanilla Kind = "vanilla"
	// Fabric 是 Fabric 加载器。
	Fabric Kind = "fabric"
	// Forge 是 Forge 加载器。
	Forge Kind = "forge"
	// NeoForge 是 NeoForge 加载器。
	NeoForge Kind = "neoforge"
	// OptiFine 是 OptiFine 加载器。
	OptiFine Kind = "optifine"
	// LiteLoader 是 LiteLoader 加载器。
	LiteLoader Kind = "liteloader"
	// LabyMod 是 LabyMod 加载器。
	LabyMod Kind = "labymod"
	// LegacyFabric 是 Legacy Fabric 加载器（1.13 之前）。
	LegacyFabric Kind = "legacyfabric"
	// Quilt 是 Quilt 加载器；仅用于识别既有版本 id，无 Resolver。
	Quilt Kind = "quilt"
)

// Spec 是一次加载器安装请求。
type Spec struct {
	Kind Kind
	// GameVersion 是所基于的原版版本，如 "1.20.4"。
	GameVersion string
	// LoaderVersion 是加载器版本；空表示 latest/stable。LabyMod 为 commitRef。
	LoaderVersion string
}

// Validate 校验请求字段。
func (s Spec) Validate() error {
	switch s.Kind {
	case Vanilla:
		return nil
	case Fabric, Forge, NeoForge, OptiFine, LiteLoader, LabyMod, LegacyFabric, Quilt:
		if strings.TrimSpace(s.GameVersion) == "" {
			return fmt.Errorf("loader: %s 需要游戏版本", s.Kind)
		}
		return nil
	default:
		return fmt.Errorf("loader: 未知加载器类型 %q", s.Kind)
	}
}

// VersionID 返回该加载器安装后的版本 id。
//
// 命名沿用社区约定，便于和已有 .minecraft 目录互相识别。
func (s Spec) VersionID() string {
	switch s.Kind {
	case Fabric:
		return fmt.Sprintf("fabric-loader-%s-%s", s.LoaderVersion, s.GameVersion)
	case LegacyFabric:
		return fmt.Sprintf("legacy-fabric-loader-%s-%s", s.LoaderVersion, s.GameVersion)
	case Forge:
		return fmt.Sprintf("%s-forge-%s", s.GameVersion, s.LoaderVersion)
	case NeoForge:
		return fmt.Sprintf("neoforge-%s", s.LoaderVersion)
	case OptiFine:
		suffix := strings.TrimPrefix(s.LoaderVersion, "OptiFine_")
		return fmt.Sprintf("%s-OptiFine_%s", s.GameVersion, suffix)
	case LiteLoader:
		return fmt.Sprintf("%s-LiteLoader", s.GameVersion)
	case LabyMod:
		return fmt.Sprintf("labymod-%s-%s", s.LoaderVersion, s.GameVersion)
	case Quilt:
		return fmt.Sprintf("quilt-loader-%s-%s", s.LoaderVersion, s.GameVersion)
	default:
		return s.GameVersion
	}
}

// MetadataURL 返回加载器版本清单的地址。
//
// 只有 Fabric/Legacy Fabric 有稳定的「直接给 JSON」端点；Forge 等加载器
// 需要先拉官方 installer 再生成版本清单，那一步在安装流程里单独处理，
// 这里返回空。
func (s Spec) MetadataURL() (string, error) {
	if err := s.Validate(); err != nil {
		return "", err
	}

	switch s.Kind {
	case Fabric, LegacyFabric:
		loaderVersion := s.LoaderVersion
		if loaderVersion == "" {
			loaderVersion = "latest"
		}
		host := "meta.fabricmc.net"
		if s.Kind == LegacyFabric {
			host = "meta.legacyfabric.net"
		}
		return fmt.Sprintf(
			"https://%s/v2/versions/loader/%s/%s/profile/json",
			host, s.GameVersion, loaderVersion,
		), nil
	default:
		return "", nil
	}
}

// Detect 从版本 id 推断加载器类型。
func Detect(versionID string) Kind {
	lower := strings.ToLower(versionID)
	switch {
	case strings.HasPrefix(versionID, "legacy-fabric-loader-"):
		return LegacyFabric
	case strings.HasPrefix(versionID, "fabric-loader-"):
		return Fabric
	case strings.HasPrefix(versionID, "quilt-loader-"):
		return Quilt
	case strings.HasPrefix(versionID, "labymod-"):
		return LabyMod
	case strings.HasPrefix(versionID, "neoforge-") || strings.Contains(versionID, "-neoforge-"):
		return NeoForge
	case strings.Contains(lower, "optifine"):
		return OptiFine
	case strings.Contains(lower, "liteloader"):
		return LiteLoader
	case strings.Contains(versionID, "-forge-"):
		return Forge
	default:
		return Vanilla
	}
}
