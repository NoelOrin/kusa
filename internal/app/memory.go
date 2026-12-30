package app

import (
	"strings"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/mc/instance"
	"github.com/NoelOrin/kusa/internal/mc/loader"
	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/platform"
)

// resolveLaunchMemory 按全局/实例策略解析最终堆内存，启动与测试共用。
func resolveLaunchMemory(cfg config.Launcher, inst instance.Instance, modsDir string, mem platform.MemoryInfo, javaBits int) memory.Resolution {
	return memory.Resolve(memory.Policy{
		Global:   memory.GlobalPolicy{Mode: cfg.Launch.MemoryMode, ManualMB: cfg.Launch.MemoryMB},
		Instance: memory.InstancePolicy{Mode: inst.EffectiveMemoryMode(), CustomMB: inst.MemoryMB},
		Auto: memory.Params{
			TotalBytes:     mem.TotalBytes,
			AvailableBytes: mem.AvailableBytes,
			ModCount:       memory.CountEnabledMods(modsDir),
			Kind:           modKindForVersion(inst.VersionID),
			Java32:         javaBits == 32,
		},
	})
}

// modKindForVersion 按版本 id 中的加载器识别自动内存档位。
func modKindForVersion(versionID string) memory.Kind {
	kind := loader.Detect(versionID)
	switch kind {
	case loader.Fabric, loader.LegacyFabric, loader.Forge, loader.NeoForge, loader.Quilt, loader.LiteLoader, loader.LabyMod:
		return memory.KindModded
	case loader.OptiFine:
		lower := strings.ToLower(versionID)
		for _, token := range []string{"forge", "fabric", "neoforge", "quilt", "liteloader", "labymod"} {
			if strings.Contains(lower, token) {
				return memory.KindModded
			}
		}
		return memory.KindOptiFine
	default:
		return memory.KindVanilla
	}
}
