package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func TestMemoryDraftsNormalizeForPreview(t *testing.T) {
	settingsDraft := draftFromSettings(SettingsView{})
	if settingsDraft.MemoryMode != memory.GlobalModeAuto || settingsDraft.DefaultMemoryMB != memory.FallbackMemoryMB {
		t.Fatalf("设置草稿默认值 = %+v", settingsDraft)
	}
	legacyCustom := draftFromInstance(InstanceView{MemoryMB: 4096})
	if legacyCustom.MemoryMode != memory.InstanceCustom || legacyCustom.MemoryMB != 4096 {
		t.Fatalf("旧实例有值应视为自定义: %+v", legacyCustom)
	}
	legacyFollow := draftFromInstance(InstanceView{MemoryMB: 0})
	if legacyFollow.MemoryMode != memory.InstanceFollow || legacyFollow.MemoryMB != memory.FallbackMemoryMB {
		t.Fatalf("旧实例为0应跟随全局: %+v", legacyFollow)
	}
	auto := draftFromInstance(InstanceView{MemoryMode: memory.InstanceAuto})
	if auto.MemoryMode != memory.InstanceAuto {
		t.Fatalf("自动方案应保留: %+v", auto)
	}
	custom := draftFromInstance(InstanceView{MemoryMode: memory.InstanceCustom, MemoryMB: 3072})
	if custom.View().MemoryMode != memory.InstanceCustom || custom.View().MemoryMB != 3072 {
		t.Fatalf("自定义方案往返异常: %+v", custom.View())
	}
}

func TestSettingsMemoryPreview(t *testing.T) {
	s := testState(PageSetupLaunch)
	s.SystemMemory = MemoryInfoView{TotalBytes: 16 << 30, AvailableBytes: 12 << 30}
	s.Instances[0] = InstanceView{Name: "survival", VersionID: "fabric-loader-0.15.11-1.20.4", MemoryMode: memory.InstanceFollow, ModCount: 120, ModKind: string(memory.KindModded)}
	s.SelectedInstance = "survival"
	s.SettingsDraft.MemoryMode = memory.GlobalModeAuto
	res := s.settingsMemoryResolution()
	if res.MemoryMB != 9830 || !res.AutoUsed || res.Auto.TotalGiB != 16 || res.Auto.AvailGiB != 12 || res.Auto.ModCount != 120 {
		t.Fatalf("自动预览 = %+v", res)
	}
	detail := s.autoMemoryDetail(res.Auto)
	if !strings.Contains(detail, "9.6") || !strings.Contains(detail, "120") {
		t.Fatalf("自动明细缺少数值: %q", detail)
	}
	s.SettingsDraft.MemoryMode = memory.GlobalModeManual
	s.SettingsDraft.DefaultMemoryMB = 4096
	res = s.settingsMemoryResolution()
	if res.MemoryMB != 4096 || res.Source != memory.SourceGlobalManual || res.AutoUsed {
		t.Fatalf("手动预览 = %+v", res)
	}
	s.Instances[0].MemoryMode = memory.InstanceAuto
	res = s.settingsMemoryResolution()
	if res.MemoryMB != 9830 || res.Source != memory.SourceAuto {
		t.Fatalf("实例自动应覆盖全局手动: %+v", res)
	}
	s.Instances[0].MemoryMode = memory.InstanceCustom
	s.Instances[0].MemoryMB = 3072
	res = s.settingsMemoryResolution()
	if res.MemoryMB != 3072 || res.Source != memory.SourceInstanceCustom {
		t.Fatalf("实例自定义预览 = %+v", res)
	}
}

func TestInstanceMemoryPreview(t *testing.T) {
	s := testState(PageInstanceSettings)
	s.SystemMemory = MemoryInfoView{TotalBytes: 16 << 30, AvailableBytes: 12 << 30}
	s.Settings.MemoryMode = memory.GlobalModeManual
	s.Settings.DefaultMemoryMB = 3072
	s.SelectedInstance = "survival"
	s.Instances[0] = InstanceView{Name: "survival", VersionID: "1.20.4", MemoryMode: memory.InstanceFollow, ModCount: 120, ModKind: string(memory.KindModded)}
	s.InstanceSettingsDraft = draftFromInstance(s.Instances[0])
	s.InstanceSettingsDraft.MemoryMode = memory.InstanceFollow
	if res := s.instanceMemoryResolution(s.Instances[0]); res.MemoryMB != 3072 || res.Source != memory.SourceGlobalManual {
		t.Fatalf("跟随全局手动 = %+v", res)
	}
	s.InstanceSettingsDraft.MemoryMode = memory.InstanceAuto
	if res := s.instanceMemoryResolution(s.Instances[0]); res.MemoryMB != 9830 || !res.AutoUsed {
		t.Fatalf("实例自动 = %+v", res)
	}
	s.InstanceSettingsDraft.MemoryMode = memory.InstanceCustom
	s.InstanceSettingsDraft.MemoryMB = 4096
	if res := s.instanceMemoryResolution(s.Instances[0]); res.MemoryMB != 4096 || res.Source != memory.SourceInstanceCustom {
		t.Fatalf("实例自定义 = %+v", res)
	}
}

func TestMemoryPagesRenderWithPreviewData(t *testing.T) {
	for _, mode := range []string{memory.GlobalModeAuto, memory.GlobalModeManual} {
		for _, lang := range []string{"zh-CN", "en-US"} {
			s := testState(PageSetupLaunch)
			s.Tr = i18n.New(lang)
			s.SettingsDraft.MemoryMode = mode
			s.SettingsDraft.DefaultMemoryMB = 4096
			s.SystemMemory = MemoryInfoView{TotalBytes: 16 << 30, AvailableBytes: 12 << 30}
			if img := ui.NewTester(s.View, 850, 500).Image(); img == nil {
				t.Fatalf("设置页渲染失败: mode=%s lang=%s", mode, lang)
			}
		}
	}
	for _, mode := range []string{memory.InstanceFollow, memory.InstanceAuto, memory.InstanceCustom} {
		s := testState(PageInstanceSettings)
		s.InstanceSettingsDraft.MemoryMode = mode
		s.InstanceSettingsDraft.MemoryMB = 4096
		s.SystemMemory = MemoryInfoView{TotalBytes: 16 << 30, AvailableBytes: 12 << 30}
		if img := ui.NewTester(s.View, 850, 500).Image(); img == nil {
			t.Fatalf("实例设置页渲染失败: mode=%s", mode)
		}
	}
}
