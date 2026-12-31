package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/theme"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func TestTabHeightTarget(t *testing.T) {
	cases := []struct {
		name                 string
		sub, active, hovered bool
		want                 float32
	}{
		{"有二级菜单·未选中收缩", true, false, false, tabShrunkHeight},
		{"有二级菜单·选中保持", true, true, false, tabHeight},
		{"有二级菜单·未选中悬停放大", true, false, true, tabHoverHeight},
		{"有二级菜单·选中悬停放大", true, true, true, tabHoverHeight},
		{"无二级菜单·常规", false, false, false, tabHeight},
		{"无二级菜单·悬停放大", false, false, true, tabHoverHeight},
	}
	for _, c := range cases {
		if got := tabHeightTarget(c.sub, c.active, c.hovered); got != c.want {
			t.Fatalf("%s: got %.0f, want %.0f", c.name, got, c.want)
		}
	}
}

func TestSidebarTabHoverTracksPointer(t *testing.T) {
	s := testState(PageLaunch)
	mgr, err := theme.NewManager(theme.Launcher(), "")
	if err != nil {
		t.Fatal(err)
	}
	s.Theme = mgr
	if s.tabHover != -1 {
		t.Fatalf("初始 tabHover = %d, want -1", s.tabHover)
	}
	tester := ui.NewTester(s.View, 850, 520)
	r, ok := tester.Find(s.tr(i18n.TabDownload))
	if !ok {
		t.Fatal("未找到下载标签")
	}
	tester.Move(r.X+r.W/2, r.Y+r.H/2)
	tester.Frame()
	if s.tabHover != 1 {
		t.Fatalf("悬停下载后 tabHover = %d, want 1", s.tabHover)
	}
	tester.Move(700, 440)
	tester.Frame()
	if s.tabHover != -1 {
		t.Fatalf("移开后 tabHover = %d, want -1", s.tabHover)
	}
}

func TestToolsEntriesHiddenFromSidebar(t *testing.T) {
	s := testState(PageLaunch)
	tester := ui.NewTester(s.View, 850, 520)
	for _, label := range []string{"工具", "清理", "崩溃分析", "任务列表"} {
		if _, ok := tester.Find(label); ok {
			t.Fatalf("侧栏不应显示工具入口 %q", label)
		}
	}
	if len(Tabs()) != 4 {
		t.Fatalf("侧栏标签数量 = %d, want 4", len(Tabs()))
	}
}

func TestCrashEntryFromLogsStillReachable(t *testing.T) {
	s := testState(PageLogs)
	s.Crashes = []CrashView{{At: 1700000000, Instance: "survival", Reason: "oom"}}
	tester := ui.NewTester(s.View, 850, 960)
	if err := tester.Click(s.tr(i18n.ActionCrashAnalysis)); err != nil {
		t.Fatalf("日志页崩溃分析入口不可点击: %v", err)
	}
	if s.Page != PageCrash {
		t.Fatalf("日志页崩溃分析入口跳转 = %v, want PageCrash", s.Page)
	}
	if !s.Back() || s.Page != PageLogs {
		t.Fatalf("崩溃分析返回来源页失败: %v", s.Page)
	}
}
