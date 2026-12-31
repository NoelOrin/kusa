package ui

import "strings"

// loaderDisplayName 返回加载器的展示名称；未知标识原样返回。
func loaderDisplayName(loaderID string) string {
	switch strings.ToLower(strings.TrimSpace(loaderID)) {
	case "", "vanilla":
		return "Vanilla"
	case "fabric":
		return "Fabric"
	case "legacyfabric":
		return "Legacy Fabric"
	case "forge":
		return "Forge"
	case "neoforge":
		return "NeoForge"
	case "quilt":
		return "Quilt"
	case "optifine":
		return "OptiFine"
	case "liteloader":
		return "LiteLoader"
	case "labymod":
		return "LabyMod"
	default:
		return strings.TrimSpace(loaderID)
	}
}

// instanceVersionLine 返回实例的版本展示串：Minecraft 版本，有加载器时追加「· 加载器」。
func instanceVersionLine(inst InstanceView) string {
	ver := strings.TrimSpace(inst.GameVersion)
	if ver == "" {
		ver = strings.TrimSpace(inst.VersionID)
	}
	if loader := strings.TrimSpace(inst.LoaderID); loader != "" {
		if ver == "" {
			return loaderDisplayName(loader)
		}
		return ver + " · " + loaderDisplayName(loader)
	}
	return ver
}
