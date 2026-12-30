package app

import (
	"context"
	"image/color"
	"testing"
	"time"

	mygo "github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/theme"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// TestSetThemeModeTriggersFullWindowFlash 验证经真实配置链路切换明暗（SetConfig → 事件 → UI）时，
// 界面也播放满窗色块过渡，而不是直接跳到暗色主题。
func TestSetThemeModeTriggersFullWindowFlash(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	tester := mygo.NewTester(a.UI.View, 850, 500)
	light := a.Theme.Current().Config.Tokens(false).Primary
	tester.Frame()
	if err := a.cmdSetThemeMode(context.Background(), string(theme.ModeDark)); err != nil {
		t.Fatalf("cmdSetThemeMode(dark): %v", err)
	}
	tester.Frame()
	if !tester.FramePending() {
		t.Fatal("暗色切换未触发满窗色块过渡动画")
	}
	assertCorner := func(label string, want mygo.Color) {
		t.Helper()
		got := tester.Image().RGBAAt(2, 2)
		if got != (color.RGBA{R: want.R, G: want.G, B: want.B, A: want.A}) {
			t.Fatalf("%s: got=%v want=%v", label, got, want)
		}
	}
	assertCorner("切换首帧应为旧主色色块", light)
	dark := a.Theme.Current().Config.Tokens(true).Primary
	frames := motion.ThemeFlash()
	tester.Advance(frames[1].At + 40*time.Millisecond)
	assertCorner("渐变完成后应为新主色色块", dark)
	tester.Advance(frames[len(frames)-1].At)
	darkBg := a.Theme.Current().Config.Tokens(true).BgBase
	assertCorner("淡出结束后应为暗色界面背景", darkBg)
}
