package ui

import (
	"fmt"
	"math"

	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// memoryParamsFor 构造某个实例的自动内存输入（UI 预览使用，与 app 启动共用 memory.Auto）。
func (s *State) memoryParamsFor(inst InstanceView) memory.Params {
	return memory.Params{
		TotalBytes:     s.SystemMemory.TotalBytes,
		AvailableBytes: s.SystemMemory.AvailableBytes,
		ModCount:       inst.ModCount,
		Kind:           memory.NormalizeKind(memory.Kind(inst.ModKind)),
	}
}

// settingsMemoryResolution 用设置草稿的全局策略与当前实例方案计算预览。
func (s *State) settingsMemoryResolution() memory.Resolution {
	inst, _ := s.selectedInstanceView()
	return memory.Resolve(memory.Policy{
		Global: memory.GlobalPolicy{
			Mode:     s.SettingsDraft.MemoryMode,
			ManualMB: int(math.Round(s.SettingsDraft.DefaultMemoryMB)),
		},
		Instance: memory.InstancePolicy{Mode: inst.MemoryMode, CustomMB: inst.MemoryMB},
		Auto:     s.memoryParamsFor(inst),
	})
}

// instanceMemoryResolution 用实例设置草稿与已保存的全局设置计算预览。
func (s *State) instanceMemoryResolution(inst InstanceView) memory.Resolution {
	return memory.Resolve(memory.Policy{
		Global: memory.GlobalPolicy{
			Mode:     s.Settings.MemoryMode,
			ManualMB: s.Settings.DefaultMemoryMB,
		},
		Instance: memory.InstancePolicy{
			Mode:     s.InstanceSettingsDraft.MemoryMode,
			CustomMB: int(math.Round(s.InstanceSettingsDraft.MemoryMB)),
		},
		Auto: s.memoryParamsFor(inst),
	})
}

// memorySystemText 返回物理内存与可用内存摘要；无法读取时返回空。
func (s *State) memorySystemText(res memory.Result) string {
	if res.Fallback || res.TotalGiB == 0 {
		return ""
	}
	return fmt.Sprintf(s.tr(i18n.SettingsMemorySystem), res.TotalGiB, res.AvailGiB)
}

// autoMemoryDetail 返回自动算法明细（含回退提示）。
func (s *State) autoMemoryDetail(res memory.Result) string {
	if res.Fallback {
		return s.tr(i18n.SettingsMemoryFallback)
	}
	return fmt.Sprintf(s.tr(i18n.SettingsMemoryAutoDetail), res.AllocGiB, res.TotalGiB, res.AvailGiB, res.ModCount)
}
