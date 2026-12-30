package modpack

import (
	"fmt"
	"strings"
)

// mmcPack 是 MultiMC mmc-pack.json 的字段子集。
type mmcPack struct {
	Components []struct {
		UID     string `json:"uid"`
		Version string `json:"version"`
	} `json:"components"`
}

// parseMultiMC 解析 mmc-pack.json，并从 instance.cfg 读取实例名称。
func parseMultiMC(a *packArchive) (Manifest, error) {
	var pack mmcPack
	if err := decodeEntry(a.entries["mmc-pack.json"], &pack); err != nil {
		return Manifest{}, fmt.Errorf("%w: 解析 mmc-pack.json 失败: %v", ErrInvalidPack, err)
	}
	if len(pack.Components) == 0 {
		return Manifest{}, fmt.Errorf("%w: MultiMC 整合包缺少 components", ErrInvalidPack)
	}
	m := Manifest{Format: FormatMultiMC}
	for _, c := range pack.Components {
		switch c.UID {
		case "org.lwjgl":
			continue
		case "net.minecraft":
			m.MCVersion = c.Version
		case "net.minecraftforge":
			if strings.HasPrefix(c.Version, "0.") {
				m.LoaderID, m.LoaderVersion = "cleanroom", c.Version
			} else {
				m.LoaderID, m.LoaderVersion = "forge", c.Version
			}
		case "net.neoforged":
			m.LoaderID, m.LoaderVersion = "neoforge", c.Version
		case "net.fabricmc.fabric-loader":
			m.LoaderID, m.LoaderVersion = "fabric", c.Version
		case "org.quiltmc.quilt-loader":
			return Manifest{}, fmt.Errorf("%w: 不支持 Quilt 加载器", ErrInvalidPack)
		}
	}
	if cfg, ok := a.entries["instance.cfg"]; ok {
		data, err := readEntryBytes(cfg, maxManifestSize)
		if err != nil {
			return Manifest{}, fmt.Errorf("%w: 读取 instance.cfg 失败: %v", ErrInvalidPack, err)
		}
		m.Name = parseInstanceName(string(data))
	}
	m.Overrides = a.collectOverrides(
		overrideRule{Prefix: ".minecraft/"},
		overrideRule{Prefix: "libraries/", DestPrefix: "libraries/"},
	)
	return m, nil
}

// parseInstanceName 读取 MultiMC instance.cfg 中以 name= 开头的行。
func parseInstanceName(content string) string {
	content = strings.TrimPrefix(content, "\ufeff")
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		if strings.TrimSpace(key) == "name" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
