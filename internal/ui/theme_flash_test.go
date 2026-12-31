package ui

import (
	"context"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/theme"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// themeFlashProbe 取样窗口四角与中上方的像素，覆盖标题栏、侧栏与卡片区，
// 避开中央的旋转加载图标。
func themeFlashProbe(img *image.RGBA) []ui.Color {
	b := img.Bounds()
	pts := [][2]int{{2, 2}, {b.Dx() - 3, 2}, {2, b.Dy() - 3}, {b.Dx() - 3, b.Dy() - 3}, {b.Dx() / 2, b.Dy() / 4}}
	out := make([]ui.Color, len(pts))
	for i, pt := range pts {
		c := img.RGBAAt(pt[0], pt[1])
		out[i] = ui.Color{R: c.R, G: c.G, B: c.B, A: c.A}
	}
	return out
}

// themeFlashSpinnerSignature 返回窗口中央 40×40 区域的像素指纹，
// 用于观察加载图标是否绘制与旋转。
func themeFlashSpinnerSignature(img *image.RGBA, block ui.Color) (int, uint64) {
	cx, cy := img.Bounds().Dx()/2, img.Bounds().Dy()/2
	n, sum := 0, uint64(0)
	for y := cy - 20; y < cy+20; y++ {
		for x := cx - 20; x < cx+20; x++ {
			c := img.RGBAAt(x, y)
			if got := (ui.Color{R: c.R, G: c.G, B: c.B, A: c.A}); got != block {
				n++
				sum += uint64(x*31+y*17+1) * (uint64(c.R) + uint64(c.G)*3 + uint64(c.B)*7)
			}
		}
	}
	return n, sum
}

// testThemeFlashState 构造会切换主题的测试状态。
func testThemeFlashState(t *testing.T) (*State, *theme.Manager) {
	t.Helper()
	s := testState(PageLaunch)
	shu := theme.Presets()[1] // 内置色板「朱」：与默认草主题主色不同。
	ai := theme.Presets()[2]  // 内置色板「藍」：用于验证连续切换主题时动画会重播。
	s.Themes[shu.Name], s.Themes[ai.Name] = shu, ai
	mgr, err := theme.NewManager(theme.Launcher(), "")
	if err != nil {
		t.Fatal(err)
	}
	s.Theme = mgr
	s.Settings.ThemeName, s.SettingsDraft.ThemeName = theme.Launcher().Name, theme.Launcher().Name
	return s, mgr
}

// TestThemeSwitchCoversWindowWithColorBlockAndFades 验证主题切换时整个视图先变为满窗
// 旧主色色块（系统窗口控件由系统绘制在视图之上，不受色块影响）、渐变为新主色、停留后
// 淡出露出新主题界面，最终动画结束不再维持覆盖层。
func TestThemeSwitchCoversWindowWithColorBlockAndFades(t *testing.T) {
	s, mgr := testThemeFlashState(t)
	shu, ai := theme.Presets()[1], theme.Presets()[2]
	from := mgr.Current().Config.Tokens(false).Primary
	tester := ui.NewTester(s.View, 850, 500)

	// 经配置变更事件切换主题：模拟真实换色，管理器与界面同步切换。
	s.applyConfigChanged(event.ConfigChanged{Theme: shu.Name})
	tester.Frame()
	to := mgr.Current().Config.Tokens(false).Primary
	if from == to {
		t.Fatalf("切换前后主色相同，无法观察渐变: %+v", from)
	}
	if !tester.FramePending() {
		t.Fatal("主题切换后应处于动画播放中")
	}

	frames := motion.ThemeFlash()
	filledAt, holdEnd, total := frames[1].At, frames[2].At, frames[len(frames)-1].At
	full := func(label string, img *image.RGBA, want ui.Color) {
		t.Helper()
		for _, c := range themeFlashProbe(img) {
			if c != want {
				t.Fatalf("%s: 色块应为 %+v，取样得到 %+v", label, want, c)
			}
		}
	}

	// 0ms：整个视图被旧主色的实心色块填满（含标题栏区域）。
	full("0ms", tester.Image(), from)

	// 渐变中段：整窗像素已是旧新主色按关键帧曲线混合后的同一颜色。
	// Tester 按 60Hz 出帧，前进整帧数才正好停在取样的时刻；取渐变中点为样点。
	frameStep := time.Second / 60
	midAt := time.Duration(int((filledAt/2)/frameStep)) * frameStep
	tester.Advance(midAt)
	want := motion.MixColor(from, to, frames[1].Ease(float32(midAt)/float32(filledAt)))
	mid := themeFlashProbe(tester.Image())
	for _, c := range mid {
		for _, d := range []int{int(c.R) - int(want.R), int(c.G) - int(want.G), int(c.B) - int(want.B)} {
			if d < -1 || d > 1 {
				t.Fatalf("渐变中段应为 %+v，取样得到 %+v", want, c)
			}
		}
	}

	// 渐变完成：整个视图变为新主色的实心色块。
	tester.Advance(filledAt - midAt)
	full("filled", tester.Image(), to)

	// 停留结束：仍是满窗新主色色块。
	tester.Advance(holdEnd - filledAt)
	full("hold-end", tester.Image(), to)

	// 淡出中段：色块变透明，露出新的界面；界面像素不再等于纯色块。
	tester.Advance((total - holdEnd) / 2)
	fade := themeFlashProbe(tester.Image())[2]
	if fade == to || fade == ui.Hex("#ffffff") {
		t.Fatalf("淡出中段应混合色块与界面，得到 %+v", fade)
	}

	// 结束：覆盖层完全透明，主题伴随动画自然收束后不再请求帧，界面已是新主题。
	remaining := total - holdEnd - (total-holdEnd)/2
	if remaining > 0 {
		tester.Advance(remaining)
	}
	for i := 0; i < 10 && tester.FramePending(); i++ {
		tester.Advance(50 * time.Millisecond)
	}
	if tester.FramePending() {
		t.Fatal("主题切换动画结束后不应继续请求帧")
	}
	if got := themeFlashProbe(tester.Image())[2]; got == to {
		t.Fatalf("动画结束后界面不应仍被主色块覆盖: %+v", got)
	}
	if got := mgr.Current().Theme.Name; got != shu.Name {
		t.Fatalf("主题应已切到 %s，得到 %s", shu.Name, got)
	}

	// 再次切换主题：必须重新从满窗旧主色（本轮的新主色）开始播放，而不是沿用已播完的进度。
	s.applyConfigChanged(event.ConfigChanged{Theme: ai.Name})
	tester.Frame()
	if !tester.FramePending() {
		t.Fatal("再次切换主题应重新播放动画")
	}
	full("replay-0ms", tester.Image(), to)
	tester.Advance(filledAt)
	full("replay-filled", tester.Image(), mgr.Current().Config.Tokens(false).Primary)
}

// TestThemeFlashSpinsLoaderAtCenter 验证色块中央的旋转加载图标随动画转动，
// 并在淡出后与色块一起消失。
func TestThemeFlashSpinsLoaderAtCenter(t *testing.T) {
	s, mgr := testThemeFlashState(t)
	shu := theme.Presets()[1]
	tester := ui.NewTester(s.View, 850, 500)
	from := mgr.Current().Config.Tokens(false).Primary
	s.applyConfigChanged(event.ConfigChanged{Theme: shu.Name})
	tester.Frame()
	to := mgr.Current().Config.Tokens(false).Primary
	frames := motion.ThemeFlash()

	first, sig := themeFlashSpinnerSignature(tester.Image(), from)
	if first == 0 || sig == 0 {
		t.Fatal("主题切换色块中央应绘制旋转加载图标")
	}
	frameStep := time.Second / 60
	midAt := time.Duration(int((200*time.Millisecond)/frameStep)) * frameStep
	tester.Advance(midAt)
	block := motion.MixColor(from, to, frames[1].Ease(float32(midAt)/float32(frames[1].At)))
	_, rotated := themeFlashSpinnerSignature(tester.Image(), block)
	if rotated == 0 {
		t.Fatal("旋转中段色块中央应仍显示加载图标")
	}
	if sig == rotated {
		t.Fatal("加载图标应随帧旋转，而不是静止不动")
	}

	tester.Advance(frames[len(frames)-1].At)
	for i := 0; i < 10 && tester.FramePending(); i++ {
		tester.Advance(50 * time.Millisecond)
	}
	if s.themeFlashActive || tester.FramePending() {
		t.Fatal("动画结束后应停止色块与加载图标绘制")
	}
	if got := mgr.Current().Theme.Name; got != shu.Name {
		t.Fatalf("主题应已切到 %s，得到 %s", shu.Name, got)
	}
}

// TestDarkModeTogglePlaysSameFullWindowFlash 验证浅色/暗色切换也走同一满窗色块过渡：
// 旧主色色块 → 缓入快出到新主色 → 停留 → 淡出到暗色界面（系统窗口控件始终浮在视图之上）。
func TestDarkModeTogglePlaysSameFullWindowFlash(t *testing.T) {
	s, mgr := testThemeFlashState(t)
	// 与 app.SetConfig 一致：先更新共享主题表与管理器，再广播配置变更让界面同步。
	s.Commands.SetThemeMode = func(_ context.Context, mode string) error {
		spec := s.Themes[theme.Launcher().Name]
		spec.Mode = theme.Mode(mode)
		s.Themes[spec.Name] = spec
		if err := mgr.Set(spec); err != nil {
			return err
		}
		s.applyConfigChanged(event.ConfigChanged{Theme: spec.Name})
		return nil
	}
	from := mgr.Current().Config.Tokens(false).Primary
	tester := ui.NewTester(s.View, 850, 500)
	if err := tester.Click(i18n.New(i18n.LangChinese).T(i18n.ThemeToggleDark)); err != nil {
		t.Fatalf("点击暗色切换按钮: %v", err)
	}
	tester.Frame()
	to := mgr.Current().Config.Tokens(true).Primary
	if from == to {
		t.Fatalf("切换前后主色相同，无法观察渐变: %+v", from)
	}
	if !tester.FramePending() {
		t.Fatal("暗色切换后应处于动画播放中")
	}

	frames := motion.ThemeFlash()
	filledAt, holdEnd, total := frames[1].At, frames[2].At, frames[len(frames)-1].At
	full := func(label string, want ui.Color) {
		t.Helper()
		for _, c := range themeFlashProbe(tester.Image()) {
			if c != want {
				t.Fatalf("%s: 色块应为 %+v，取样得到 %+v", label, want, c)
			}
		}
	}

	full("0ms", from)
	tester.Advance(filledAt)
	full("filled", to)
	tester.Advance(holdEnd - filledAt)
	full("hold-end", to)
	tester.Advance(total - holdEnd)
	for i := 0; i < 10 && tester.FramePending(); i++ {
		tester.Advance(50 * time.Millisecond)
	}
	if tester.FramePending() {
		t.Fatal("暗色切换动画结束后不应继续请求帧")
	}
	if got := mgr.Mode(); got != theme.ModeDark {
		t.Fatalf("主题模式应已切到暗色，得到 %v", got)
	}
	darkBg := mgr.Current().Config.Tokens(true).BgBase
	c := tester.Image().RGBAAt(2, 2)
	if got := (ui.Color{R: c.R, G: c.G, B: c.B, A: c.A}); got != darkBg {
		t.Fatalf("淡出结束后应露出暗色界面背景 %+v，得到 %+v", darkBg, got)
	}

	// 再次切回浅色：必须重新从满窗暗色主色开始播放，而不是直接跳到浅色界面。
	if err := tester.Click(i18n.New(i18n.LangChinese).T(i18n.ThemeToggleLight)); err != nil {
		t.Fatalf("点击浅色切换按钮: %v", err)
	}
	tester.Frame()
	if !tester.FramePending() {
		t.Fatal("再次切换明暗后应重新播放动画")
	}
	full("light-replay-0ms", to)
	tester.Advance(filledAt)
	full("light-replay-filled", from)
	tester.Advance(total)
	for i := 0; i < 10 && tester.FramePending(); i++ {
		tester.Advance(50 * time.Millisecond)
	}
	if got := mgr.Mode(); got != theme.ModeLight {
		t.Fatalf("主题模式应已切回浅色，得到 %v", got)
	}
}

// TestBeatThemeTriggersOnDarkModeChangeEvenWithSamePrimary 验证明暗模式本身变化也会触发过渡，
// 不依赖浅色与暗色的主色恰好不同。
func TestBeatThemeTriggersOnDarkModeChangeEvenWithSamePrimary(t *testing.T) {
	s := NewState(i18n.LangChinese)
	p := ui.Hex("#4a7436")
	s.beatTheme(&lobetheme.Tokens{Primary: p})
	s.beatTheme(&lobetheme.Tokens{Primary: p, Dark: true})
	if s.themeRun != 1 {
		t.Fatalf("主色不变但明暗切换也应触发主题过渡，themeRun = %d", s.themeRun)
	}
	s.beatTheme(&lobetheme.Tokens{Primary: p, Dark: true})
	if s.themeRun != 1 {
		t.Fatalf("明暗稳定后不应重复触发主题过渡，themeRun = %d", s.themeRun)
	}
}
