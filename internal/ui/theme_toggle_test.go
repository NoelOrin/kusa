package ui

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/theme"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func TestSidebarThemeToggleSwitchesModes(t *testing.T) {
	s := testState(PageLaunch)
	mgr, err := theme.NewManager(theme.Launcher(), "")
	if err != nil {
		t.Fatal(err)
	}
	s.Theme = mgr
	var got []string
	s.Commands.SetThemeMode = func(_ context.Context, mode string) error {
		got = append(got, mode)
		return mgr.SetMode(theme.Mode(mode))
	}
	tester := ui.NewTester(s.View, 850, 500)
	darkLabel := i18n.New(i18n.LangChinese).T(i18n.ThemeToggleDark)
	if _, ok := tester.Find(darkLabel); !ok {
		t.Fatalf("浅色下左下角应显示切换按钮 %q", darkLabel)
	}
	if err := tester.Click(darkLabel); err != nil {
		t.Fatalf("点击暗色切换按钮: %v", err)
	}
	tester.Frame()
	if len(got) != 1 || got[0] != string(theme.ModeDark) || mgr.Mode() != theme.ModeDark {
		t.Fatalf("第一次切换 = %v，模式 %v", got, mgr.Mode())
	}
	lightLabel := i18n.New(i18n.LangChinese).T(i18n.ThemeToggleLight)
	if _, ok := tester.Find(lightLabel); !ok {
		t.Fatalf("暗色下左下角应显示切换按钮 %q", lightLabel)
	}
	if err := tester.Click(lightLabel); err != nil {
		t.Fatalf("点击浅色切换按钮: %v", err)
	}
	tester.Frame()
	if len(got) != 2 || got[1] != string(theme.ModeLight) || mgr.Mode() != theme.ModeLight {
		t.Fatalf("第二次切换 = %v，模式 %v", got, mgr.Mode())
	}
}
