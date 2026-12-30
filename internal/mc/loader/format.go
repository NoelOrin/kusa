package loader

// EntryLabel 是加载器版本条目的结构化标签，显示文案由 ui/i18n 负责。
type EntryLabel struct {
	Key  string
	Args map[string]string
}

// Label 生成加载器条目的结构化标签。
func Label(kind Kind, entry Entry) EntryLabel {
	switch kind {
	case Fabric, LegacyFabric, NeoForge:
		return EntryLabel{Key: typeLabelKey(entry.ReleaseType)}
	case LabyMod:
		if entry.ReleaseType == "snapshot" {
			return EntryLabel{Key: "Download.Version.Type.Snapshot"}
		}
		return EntryLabel{Key: "Download.Version.Type.Stable"}
	case Forge:
		args := map[string]string{
			"category":    entry.Category,
			"releaseTime": entry.ReleaseTime,
			"recommended": "false",
		}
		if entry.Recommended {
			args["recommended"] = "true"
		}
		return EntryLabel{Key: "loader.forge.entry", Args: args}
	case OptiFine:
		args := map[string]string{
			"type":        typeLabelKey(entry.ReleaseType),
			"releaseTime": entry.ReleaseTime,
			"forge":       entry.RequiredForgeVersion,
			"neoforge":    entry.RequiredNeoForgeVersion,
			"compat":      optiFineCompat(entry),
		}
		return EntryLabel{Key: "loader.optifine.entry", Args: args}
	case LiteLoader:
		return EntryLabel{Key: "loader.liteloader.entry", Args: map[string]string{
			"type":        typeLabelKey(entry.ReleaseType),
			"releaseTime": entry.ReleaseTime,
		}}
	default:
		return EntryLabel{Key: typeLabelKey(entry.ReleaseType)}
	}
}

// typeLabelKey 把 ReleaseType 映射为文案 key。
func typeLabelKey(releaseType string) string {
	switch releaseType {
	case "stable":
		return "Download.Version.Type.Stable"
	case "snapshot":
		return "Download.Version.Type.Snapshot"
	case "beta", "alpha":
		return "Download.Version.Type.Preview"
	default:
		return "Download.Version.Type.Release"
	}
}

// optiFineCompat 描述 OptiFine 与 Forge/NeoForge 的兼容类别。
func optiFineCompat(entry Entry) string {
	if entry.RequiredNeoForgeVersion != "" {
		return "neoforge"
	}
	if entry.RequiredForgeVersion != "" {
		return "forge"
	}
	return "incompatible"
}
