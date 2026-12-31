package ui

import (
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// viewTitleBar 绘制纸面标题栏：左侧草字印标与 wordmark，中间路径，右侧给系统控件让位；
// 打开辅助页时改为返回按钮 + 页面标题。
//
// 窗口使用隐藏标题栏（mygo.WindowOptions.TitleBarStyle）：macOS 信号灯与 Windows/Linux
// 窗口按钮由系统按原生样式绘制在视图之上，c.TitleBar() 给出它们占用的左右空间，全屏时为零。
func (s *State) viewTitleBar(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	bar := c.TitleBar()
	// 内容让开系统控件；无控件（全屏或无按钮的桌面）时退回默认左留白。
	left := max(bar.Left+titleBarControlsGap, titleBarPadLeft)
	right := bar.Right

	ui.Row(c).FillWidth().Height(titleBarHeight).DragWindow().
		Gap(11).AlignItems(ui.Center).Children(func() {
		if s.CanBack() {
			ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(left)
				btn := uiTitleButton(c, lucide.ArrowLeft(), 28)
				if btn.Clicked() {
					s.Back()
				}
				ui.Text(c, s.tr(LabelKey(s.Page))).FontSize(14).FontWeight(600).
					LetterSpacing(.5).TextColor(tk.Text).SingleLine()
			})
			ui.Row(c).Grow(1).Basis(0).Justify(ui.End).AlignItems(ui.Center).Children(func() {
				if right > 0 {
					ui.Box(c).Width(right)
				}
			})
			return
		}

		// 左：系统控件之后的 kusa wordmark。
		ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(left)
			ui.Row(c).AlignItems(ui.Center).Gap(6).Translate(0, -1.5).Children(func() {
				brandSeal(c, 22)
				brandWordmark(c, 2, tk.Text)
			})
		})

		// 中：主标签 / 子页路径。
		ui.Row(c).Grow(1).Basis(0).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Background(tk.FillSecondary).Radius(999).Padding(5, 10, 5, 10).
				Key(s.titleText()).Transition(motion.Crumb).Children(func() {
				ui.Text(c, s.titleText()).FontSize(7.5).LetterSpacing(2.2).Font(monoFont).
					TextColor(tk.TextTertiary).SingleLine()
			})
		})

		// 右：为右侧系统控件留位（Windows 的最小化/最大化/关闭等）。
		ui.Row(c).Grow(1).Basis(0).Justify(ui.End).AlignItems(ui.Center).Children(func() {
			if right > 0 {
				ui.Box(c).Width(right)
			}
		})
	})
}
