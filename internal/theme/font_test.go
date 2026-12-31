package theme

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRegisterUIFont(t *testing.T) {
	if err := RegisterUIFont(); err != nil {
		t.Fatalf("RegisterUIFont: %v", err)
	}
	if err := RegisterUIFont(); err != nil {
		t.Fatalf("RegisterUIFont 重复调用: %v", err)
	}
	found := false
	for _, f := range ui.FontFamilies() {
		if f.Name == "Noto Sans SC" && f.Registered {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("内置字体未注册到 MyGo 文本系统")
	}
}

func TestManagerApplyUsesEmbeddedUIFont(t *testing.T) {
	if err := RegisterUIFont(); err != nil {
		t.Fatalf("RegisterUIFont: %v", err)
	}
	for _, mode := range []Mode{ModeSystem, ModeDark, ModeLight} {
		m, err := NewManager(Default(), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if err := m.SetMode(mode); err != nil {
			t.Fatal(err)
		}
		var gotFont string
		var gotDark bool
		view := func(c *ui.Context) {
			m.Apply(c)
			gotFont = c.Theme().Font
			gotDark = c.Theme().Dark
		}
		tester := ui.NewTester(view, 120, 40)
		tester.Frame()
		if gotFont != UIFontFamily {
			t.Fatalf("mode %q 主题字体 = %q, want %q", mode, gotFont, UIFontFamily)
		}
		if mode == ModeDark && !gotDark {
			t.Fatalf("mode %q 未应用深色主题", mode)
		}
		if mode == ModeLight && gotDark {
			t.Fatalf("mode %q 未应用浅色主题", mode)
		}
		if tester.Image() == nil {
			t.Fatalf("mode %q 渲染失败", mode)
		}
	}
}
