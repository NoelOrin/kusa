package ui

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// beatTheme 在主题主色或明暗模式变化时递增计数，让主题切换（含暗色切换）播放满窗色块过渡。
func (s *State) beatTheme(tk *lobetheme.Tokens) {
	if s.lastAccent == (ui.Color{}) {
		s.lastAccent = tk.Primary
		s.fromAccent = tk.Primary
		s.lastDark = tk.Dark
		return
	}
	if s.lastAccent != tk.Primary || s.lastDark != tk.Dark {
		s.fromAccent = s.lastAccent
		s.lastAccent = tk.Primary
		s.lastDark = tk.Dark
		s.themeRun++
		s.themeFlashActive = true
	}
}

// themeFlash 绘制主题切换的满窗色块：整个窗口先变为旧主色实心色块，再缓慢渐变到新主色，
// 中央显示旋转加载图标并随色块一同淡出，停留片刻后露出新主题界面；
// 由覆盖全窗的纯色层承载动画、穿透点击，完成即不再绘制。
func (s *State) themeFlash(c *ui.Context) {
	if !s.themeFlashActive {
		return
	}
	tk := lobetheme.TokensOf(c)
	block := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().PassThrough()
	// 键随运行编号变化：每次切换都新建关键帧序列，从满窗旧主色的进度 0 重播。
	progress := block.Keyframes(themeFlashKey(s.themeRun), motion.ThemeFlash(), ui.KeyframeOptions{Run: s.themeRun})
	if progress >= 1 {
		s.themeFlashActive = false
		return
	}
	alpha := motion.FlashAlpha(progress)
	base := motion.MixColor(s.fromAccent, tk.Primary, motion.FlashColorT(progress))
	block.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, ui.RGBA(base.R, base.G, base.B, alpha), 0)
	})
	block.Children(func() {
		spin := ui.Icon(c, lucide.LoaderCircle()).FontSize(30).
			TextColor(ui.RGBA(255, 255, 255, alpha))
		spin.Rotate(spin.Loop(themeFlashKey(s.themeRun), 800*time.Millisecond, ui.Linear) * 360)
	})
}
