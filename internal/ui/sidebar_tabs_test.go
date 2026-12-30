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
