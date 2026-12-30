package ui

import (
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

const (
	// monoFont 是编号与小标签使用的等宽字体；其余文字沿用 system-ui 无衬线字体。
	monoFont = "monospace"
	// paperDotSpacing、paperDotDiameter 定义白底像素纸纹：疏朗 18px 间距、2.2px 方点。
	paperDotSpacing  = float32(18)
	paperDotDiameter = float32(2.2)
)

// cardShadow 返回卡片的柔和投影：浅色下是草墨色淡影，深色下加深以拉开层次。
func cardShadow(tk *lobetheme.Tokens) ui.Color {
	alpha := float32(0.12)
	if tk.Dark {
		alpha = 0.42
	}
	return ui.RGBA(24, 36, 20, alpha)
}

// tint 返回带透明度的语义色，用于点阵、卡片纹理与悬停态。
func tint(c ui.Color, alpha float32) ui.Color {
	return ui.RGBA(c.R, c.G, c.B, alpha)
}

// drawPaperDots 用主题主色绘制全窗像素纸纹（疏朗：18px 间距、2.2px 方点）：
// 默认是若草绿的低透明度纸纹，切换色板时随主色变化。
func drawPaperDots(p *ui.Painter, r ui.Rect, tk *lobetheme.Tokens) {
	alpha := float32(0.14)
	if tk.Dark {
		alpha = 0.10
	}
	drawDotGrid(p, r, paperDotSpacing, paperDotDiameter, tint(tk.Primary, alpha))
}

// drawPaperWatermark 在纸面右上角铺一枚巨大的淡像素草叶水印，让留白也带品牌气息。
func drawPaperWatermark(p *ui.Painter, r ui.Rect, tk *lobetheme.Tokens) {
	alpha := float32(0.065)
	if tk.Dark {
		alpha = 0.09
	}
	drawPixelBitmap(p, ui.Rect{X: r.X + r.W - 188, Y: r.Y + 46, W: 126, H: 98}, pixelWatermarkGlyph, tint(tk.Primary, alpha))
}

// uiCard 绘制白色圆角卡片：18px 圆角、细边框、柔和投影；标题前默认一枚像素草叶小标。
func uiCard(c *ui.Context, title string, children func()) ui.Element {
	return uiCardWithIcon(c, iconGrass, title, children)
}

// uiCardWithIcon 同 uiCard，并指定标题前的像素图标。
func uiCardWithIcon(c *ui.Context, icon pixelIcon, title string, children func()) ui.Element {
	tk := lobetheme.TokensOf(c)
	card := ui.Column(c).FillWidth().Background(tk.BgContainer).Border(1, tk.BorderSecondary).
		Radius(18).Padding(12, 14, 12, 14).Gap(7).Transition(motion.Theme).
		Shadow(0, 10, 26, -18, cardShadow(tk))
	card.Children(func() {
		if title != "" {
			uiCardTitle(c, icon, title, tk.TextSecondary)
		}
		ui.Column(c).FillWidth().Gap(7).Children(children)
	})
	return card
}

// uiDeveloping 绘制「开发中」占位卡片：居中的主色圆形工具图标、标题与灰色说明，供尚未开放的页面使用。
func uiDeveloping(c *ui.Context, title, hint string) {
	tk := lobetheme.TokensOf(c)
	uiCard(c, "", func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(40, 16, 42, 16).Gap(10).Children(func() {
			ui.Row(c).Size(56, 56).Radius(28).AlignItems(ui.Center).Justify(ui.Center).
				Background(tk.PrimaryFillQuaternary).Shrink(0).Children(func() {
				ui.Icon(c, lucide.Construction()).FontSize(24).TextColor(tk.Primary)
			})
			ui.Text(c, title).FontSize(17).FontWeight(700).LetterSpacing(-0.2).TextColor(tk.Text).SingleLine()
			ui.Text(c, hint).FontSize(11.5).TextColor(tk.TextTertiary).SingleLine()
		})
	})
}

// uiCardInk 绘制反白卡片：以草墨主色作底、主题底色作字；
// 浅色下是墨底白字，深色下自动反转为纸底墨字；右下角叠一枚像素草叶水印。
func uiCardInk(c *ui.Context, title string, children func()) ui.Element {
	tk := lobetheme.TokensOf(c)
	fg := tk.BgBase
	ink := tk.Text.Mix(tk.Primary, 0.18)
	card := ui.Column(c).FillWidth().Background(ink).Radius(18).Padding(12, 14, 12, 14).Gap(7).
		Transition(motion.Theme).Shadow(0, 10, 26, -18, cardShadow(tk)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			drawPixelBitmap(p, ui.Rect{X: r.X + r.W - 64, Y: r.Y + r.H - 54, W: 54, H: 42}, pixelWatermarkGlyph, tint(fg, 0.09))
		})
	card.Children(func() {
		if title != "" {
			uiCardTitle(c, iconBlock, title, tint(fg, 0.65))
		}
		ui.Column(c).FillWidth().Gap(7).Children(children)
	})
	return card
}

// uiCardTitle 绘制卡片标题：像素图标 + 无衬线小标题 + 像素虚线延长线。
func uiCardTitle(c *ui.Context, icon pixelIcon, title string, color ui.Color) {
	tk := lobetheme.TokensOf(c)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
		mark := ui.Box(c).Size(14, 14).Shrink(0)
		markColor := mark.AnimateColor("card-dot", tk.Primary, motion.ThemeColor)
		mark.Draw(func(p *ui.Painter, r ui.Rect) { drawPixelIcon(p, r, icon, markColor) })
		ui.Text(c, title).FontSize(10.5).FontWeight(600).LetterSpacing(0.6).
			TextColor(color).SingleLine()
		rule := ui.Box(c).Grow(1).Basis(0).Height(2)
		ruleColor := tint(color, 0.38)
		rule.Draw(func(p *ui.Painter, r ui.Rect) { drawPixelRule(p, r, ruleColor) })
	})
}

// drawPixelRule 绘制 2px 像素虚线：每 5px 一段实线。
func drawPixelRule(p *ui.Painter, r ui.Rect, color ui.Color) {
	for x := r.X; x < r.X+r.W; x += 5 {
		p.Fill(ui.Rect{X: x, Y: r.Y, W: min(float32(2), r.X+r.W-x), H: r.H}, color, 0)
	}
}

// drawSegmentedBar 绘制像素分段进度条：每 6px 一段 4px 实块。
func drawSegmentedBar(p *ui.Painter, r ui.Rect, color ui.Color) {
	for x := r.X; x < r.X+r.W; x += 6 {
		p.Fill(ui.Rect{X: x, Y: r.Y, W: min(float32(4), r.X+r.W-x), H: r.H}, color, 0)
	}
}

// drawDotGrid 在矩形内按给定间距画像素方点阵；按可见区域裁剪，滚动时只画可见的点。
func drawDotGrid(p *ui.Painter, r ui.Rect, spacing, dot float32, color ui.Color) {
	vis := p.Visible()
	x0, y0 := max(r.X, vis.X), max(r.Y, vis.Y)
	x1, y1 := min(r.X+r.W, vis.X+vis.W), min(r.Y+r.H, vis.Y+vis.H)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	startX := r.X + spacing/2
	if x0 > startX {
		startX += float32(math.Ceil(float64((x0-startX)/spacing))) * spacing
	}
	startY := r.Y + spacing/2
	if y0 > startY {
		startY += float32(math.Ceil(float64((y0-startY)/spacing))) * spacing
	}
	for y := startY; y < y1; y += spacing {
		for x := startX; x < x1; x += spacing {
			p.Fill(ui.Rect{X: x - dot/2, Y: y - dot/2, W: dot, H: dot}, color, 0)
		}
	}
}

// drawHalftoneMeadow 用半调点阵在框内画一轮太阳与起伏草坡，并加几笔草叶，作为启动页的点阵插图。
func drawHalftoneMeadow(p *ui.Painter, r ui.Rect, color ui.Color) {
	vis := p.Visible()
	x0, y0 := max(r.X, vis.X), max(r.Y, vis.Y)
	x1, y1 := min(r.X+r.W, vis.X+vis.W), min(r.Y+r.H, vis.Y+vis.H)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	step := r.W / 28.5
	dot := r.W / 114
	startX := r.X + step/2
	if x0 > startX {
		startX += float32(math.Ceil(float64((x0-startX)/step))) * step
	}
	startY := r.Y + step/2
	if y0 > startY {
		startY += float32(math.Ceil(float64((y0-startY)/step))) * step
	}
	for y := startY; y < y1; y += step {
		v := (y - r.Y) / r.H * 78
		for x := startX; x < x1; x += step {
			u := (x - r.X) / r.W * 120
			if meadowMask(u, v) {
				p.Fill(ui.Rect{X: x - dot/2, Y: y - dot/2, W: dot, H: dot}, color, dot/2)
			}
		}
	}
	// 草叶：三片曲线草叶叠在草坡前，作为 kusa 的品牌母题。
	drawGrassTuft(p, r, color)
}

// meadowMask 判断 120×78 画布上的一点是否落在太阳或草坡内。
func meadowMask(u, v float32) bool {
	dx, dy := u-96, v-18
	if dx*dx+dy*dy <= 9*9 {
		return true
	}
	ground := float32(61) + 4*float32(math.Sin(float64(u/19)))
	return v >= ground
}

// drawGrassTuft 在框内画三片带弧度的草叶，叶尖分别向左中右舒展。
func drawGrassTuft(p *ui.Painter, r ui.Rect, color ui.Color) {
	blade := func(baseX, tipX, tipY, half float32) {
		bx := r.X + r.W*baseX
		by := r.Y + r.H*0.88
		tx := r.X + r.W*tipX
		ty := r.Y + r.H*tipY
		w := r.W * half
		h := by - ty
		var path ui.Path
		path.MoveTo(bx-w, by)
		path.CubeTo(bx-w*0.7, by-h*0.42, tx-w*0.25, ty+h*0.28, tx, ty)
		path.CubeTo(tx+w*0.25, ty+h*0.36, bx+w*0.7, by-h*0.42, bx+w, by)
		path.Close()
		p.FillPath(&path, color)
	}
	blade(0.30, 0.20, 0.34, 0.024)
	blade(0.42, 0.40, 0.20, 0.026)
	blade(0.54, 0.64, 0.36, 0.024)
}

// uiButton 是胶囊主按钮：主题色底、白字、全圆角。
func uiButton(c *ui.Context, label string, height float32) ui.Element {
	tk := lobetheme.TokensOf(c)
	return motion.Pressable(action.Button(c, label, action.ButtonProps{Variant: action.Primary}).
		Height(height).Radius(999).FontSize(11.5).FontWeight(600).LetterSpacing(0.5).
		Transition(motion.ButtonFade).Shadow(0, 6, 14, -8, tint(tk.Primary, 0.42)))
}

// uiPlayButton 是带像素播放三角的胶囊主按钮，用于启动动作。
func uiPlayButton(c *ui.Context, label string, height float32) ui.Element {
	tk := lobetheme.TokensOf(c)
	b := action.StyleButton(c, ui.ButtonBase(c), "", action.ButtonProps{Variant: action.Primary}).
		Height(height).Radius(999).PaddingX(16).Gap(5).Transition(motion.ButtonFade).
		Shadow(0, 6, 14, -8, tint(tk.Primary, 0.42))
	playColor := tk.PrimaryForeground
	b.Children(func() {
		play := ui.Box(c).Size(9, 9).Shrink(0)
		play.Draw(func(p *ui.Painter, r ui.Rect) { drawPixelBitmap(p, r, pixelPlayGlyph, playColor) })
		ui.Text(c, label).FontSize(11.5).FontWeight(600).LetterSpacing(0.5).
			TextColor(playColor).SingleLine()
	})
	return motion.Pressable(b)
}

// uiButtonSecondary 是描边胶囊次按钮。
func uiButtonSecondary(c *ui.Context, label string) ui.Element {
	return motion.Pressable(action.Button(c, label, action.ButtonProps{Variant: action.Default}).
		Height(30).Radius(999).FontSize(11).FontWeight(500).LetterSpacing(0.4).
		Transition(motion.ButtonFade))
}

// uiLinkButton 是主色下划线文本按钮。
func uiLinkButton(c *ui.Context, label string) ui.Element {
	tk := lobetheme.TokensOf(c)
	b := ui.ButtonBase(c).Row().AlignItems(ui.Center).Padding(1, 0).Radius(2).Cursor(ui.CursorPointer)
	fg := tk.Primary
	if b.Hovered() {
		fg = tk.PrimaryHover
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(11.5).TextColor(fg).Underline().UnderlineOffset(3).SingleLine()
	})
	return b
}

// uiHint 是 11px 的三级说明文字。
func uiHint(c *ui.Context, text string) ui.Element {
	tk := lobetheme.TokensOf(c)
	return ui.Text(c, text).FontSize(11).TextColor(tk.TextTertiary).LineHeight(1.7)
}

// uiLabel 是 11.5px 的表单标签。
func uiLabel(c *ui.Context, text string) ui.Element {
	tk := lobetheme.TokensOf(c)
	return ui.Text(c, text).FontSize(11.5).TextColor(tk.TextSecondary)
}

// uiValue 是 11.5px 的只读值文字。
func uiValue(c *ui.Context, text string) ui.Element {
	tk := lobetheme.TokensOf(c)
	return ui.Text(c, text).FontSize(11.5).TextColor(tk.TextSecondary).LineHeight(1.7)
}

// uiDivider 绘制分节内的细分隔线。
func uiDivider(c *ui.Context) ui.Element {
	tk := lobetheme.TokensOf(c)
	return ui.Box(c).FillWidth().Height(1).Background(tk.BorderSecondary)
}

// uiErrorBanner 在页面顶部显示最近一次操作错误。
func (s *State) uiErrorBanner(c *ui.Context) ui.Element {
	tk := lobetheme.TokensOf(c)
	if s.LastError == "" {
		return ui.Box(c).Height(0)
	}
	return ui.Row(c).FillWidth().Padding(8, 12).Radius(12).
		Background(tint(tk.Error, 0.07)).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, s.tr(i18n.ErrorLabel)+": "+s.LastError).FontSize(11.5).TextColor(tk.Error).SingleLine()
	})
}

// uiAvatar 绘制圆形首字头像：主题色浅底、主色字、无描边。
func uiAvatar(c *ui.Context, name string, size float32) ui.Element {
	tk := lobetheme.TokensOf(c)
	return ui.Row(c).Size(size, size).AlignItems(ui.Center).Justify(ui.Center).Radius(size/2).
		Background(tk.PrimaryFillTertiary).Border(1, tk.PrimaryBorder).Shrink(0).Transition(motion.Theme).Children(func() {
		ui.Text(c, firstRune(name)).FontSize(size * 0.38).FontWeight(700).TextColor(tk.PrimaryText)
	})
}

// uiTitleButton 是标题栏上的圆形图标按钮：悬停时浅底、墨色图标。
func uiTitleButton(c *ui.Context, icon *ui.SVG, size float32) ui.Element {
	tk := lobetheme.TokensOf(c)
	b := ui.ButtonBase(c).Row().Size(size, size).AlignItems(ui.Center).Justify(ui.Center).
		Radius(999).Cursor(ui.CursorPointer).Transition(motion.Fade)
	fg := tk.TextSecondary
	if b.Hovered() {
		b = b.Background(tk.FillSecondary)
		fg = tk.Text
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(size * 0.46).TextColor(fg)
	})
	return motion.Pressable(b)
}
