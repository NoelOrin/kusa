package ui

import (
	"context"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func TestMemorySliderMaxMB(t *testing.T) {
	const gib = 1 << 30
	cases := []struct {
		name  string
		total uint64
		cur   float64
		want  float64
	}{
		{"16GB物理内存", 16 * gib, 4096, 16384},
		{"8GB物理内存", 8 * gib, 4096, 8192},
		{"物理内存超过硬上限", 128 * gib, 4096, memory.MaxMemoryMB},
		{"读取不到物理内存回退16GB", 0, 4096, 16384},
		{"向下对齐步长", 15000 * (1 << 20), 4096, 14848},
		{"保留高于物理内存的既有手动值", 16 * gib, 32768, 32768},
		{"下限不低于最小值", 64 * (1 << 20), 0, memory.MinMemoryMB},
	}
	for _, tc := range cases {
		if got := memorySliderMaxMB(tc.total, tc.cur); got != tc.want {
			t.Fatalf("%s: memorySliderMaxMB(%d, %v) = %v, want %v", tc.name, tc.total, tc.cur, got, tc.want)
		}
	}
}

func TestSettingsManualMemorySliderDrag(t *testing.T) {
	s := testState(PageSetupLaunch)
	s.SystemMemory = MemoryInfoView{TotalBytes: 16 << 30, AvailableBytes: 12 << 30}
	s.SettingsDraft.MemoryMode = memory.GlobalModeManual
	s.SettingsDraft.DefaultMemoryMB = 4096
	savedMB := 0
	s.Commands.SaveSettings = func(ctx context.Context, v SettingsView) error {
		savedMB = v.DefaultMemoryMB
		return nil
	}

	tt := ui.NewTester(s.View, 1000, 1700)
	label := s.tr(i18n.SettingsMemoryManualMB)
	a, ok := tt.AccessByRole(ui.RoleSlider, label)
	if !ok {
		t.Fatalf("未找到手动内存滑块（%s）", label)
	}
	if a.Min != memory.MinMemoryMB || a.Max != 16384 || a.Step != 256 || a.Now != 4096 {
		t.Fatalf("滑块初始参数 = min:%v max:%v step:%v now:%v", a.Min, a.Max, a.Step, a.Now)
	}

	// 点击轨道中点：值应立即按 256MB 步进吸附并写入草稿。
	cx := a.Bounds.X + a.Bounds.W/2
	cy := a.Bounds.Y + a.Bounds.H/2
	tt.ClickAt(cx, cy)
	tt.Frame()
	if s.SettingsDraft.DefaultMemoryMB != 8448 {
		t.Fatalf("点击中点后草稿值 = %v, want 8448", s.SettingsDraft.DefaultMemoryMB)
	}
	if res := s.settingsMemoryResolution(); res.MemoryMB != int(s.SettingsDraft.DefaultMemoryMB) {
		t.Fatalf("内存预览应跟随滑块: %+v", res)
	}

	// 继续向右拖拽一段距离，数值应继续增大。
	a, _ = tt.AccessByRole(ui.RoleSlider, label)
	startX, cy := a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2
	tt.Press(startX, cy)
	tt.Move(startX+100, cy)
	tt.Frame()
	tt.Release(startX+100, cy)
	if s.SettingsDraft.DefaultMemoryMB <= 8448 || math.Mod(s.SettingsDraft.DefaultMemoryMB-memory.MinMemoryMB, 256) != 0 {
		t.Fatalf("拖拽后草稿值 = %v", s.SettingsDraft.DefaultMemoryMB)
	}

	// 键盘方向键按步长微调。
	before := s.SettingsDraft.DefaultMemoryMB
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if s.SettingsDraft.DefaultMemoryMB != before-256 {
		t.Fatalf("左方向键后 = %v, want %v", s.SettingsDraft.DefaultMemoryMB, before-256)
	}

	// 保存按钮仍应提交滑块写入的值。
	if err := tt.Click(s.tr(i18n.ActionSave)); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	if savedMB != int(before-256) {
		t.Fatalf("保存的内存 = %d, want %d", savedMB, int(before-256))
	}
}

func TestInstanceCustomMemorySlider(t *testing.T) {
	s := testState(PageInstanceSettings)
	s.SystemMemory = MemoryInfoView{TotalBytes: 16 << 30, AvailableBytes: 12 << 30}
	s.SelectedInstance = "survival"
	s.Instances[0].MemoryMode = memory.InstanceCustom
	s.Instances[0].MemoryMB = 4096

	tt := ui.NewTester(s.View, 1000, 900)
	label := s.tr(i18n.InstanceMemoryCustomMB)
	a, ok := tt.AccessByRole(ui.RoleSlider, label)
	if !ok {
		t.Fatalf("未找到实例自定义内存滑块（%s）", label)
	}
	if a.Max != 16384 || a.Now != 4096 {
		t.Fatalf("实例滑块参数 = max:%v now:%v", a.Max, a.Now)
	}
	tt.ClickAt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2)
	tt.Frame()
	if s.InstanceSettingsDraft.MemoryMB != 8448 {
		t.Fatalf("实例滑块点击后草稿 = %v, want 8448", s.InstanceSettingsDraft.MemoryMB)
	}
}
func TestNumberFieldStacksWithoutOverlap(t *testing.T) {
	// 纵向字段：高级启动项里的初始内存字段应把后续提示推到输入框下方，而不是与其重叠。
	s := testState(PageSetupLaunch)
	tt := ui.NewTester(s.View, 1000, 1800)
	label, ok := tt.Find(s.tr(i18n.SettingsMemoryInitial))
	if !ok {
		t.Fatal("未找到初始内存标签")
	}
	hint, ok := tt.Find(s.tr(i18n.SettingsMemoryInitialHint))
	if !ok {
		t.Fatal("未找到初始内存提示")
	}
	if hint.Y < label.Y+48 {
		t.Fatalf("纵向数字字段塌陷: label y=%.1f hint y=%.1f", label.Y, hint.Y)
	}

	// 横向字段：管理页的并发/连接/限速输入框仍应并排等宽分布。
	m := testState(PageSetupGameManage)
	tm := ui.NewTester(m.View, 1000, 700)
	x1, ok1 := tm.Find(m.tr(i18n.SettingsMaxConcurrent))
	x2, ok2 := tm.Find(m.tr(i18n.SettingsMaxConnections))
	x3, ok3 := tm.Find(m.tr(i18n.SettingsSpeedLimit))
	if !ok1 || !ok2 || !ok3 {
		t.Fatal("未找到管理页数字字段标签")
	}
	if x1.X >= x2.X || x2.X >= x3.X || math.Abs(float64((x2.X-x1.X)-(x3.X-x2.X))) > 40 {
		t.Fatalf("横向数字字段未等宽并排: %.1f %.1f %.1f", x1.X, x2.X, x3.X)
	}
}
