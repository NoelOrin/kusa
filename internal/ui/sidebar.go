package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// viewSidebar 绘制左侧索引侧栏：顶部是常驻的主题色启动卡，其下是编号主标签与子页目录。
func (s *State) viewSidebar(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	ui.Column(c).Width(sidebarWidth).Background(tint(tk.Primary, 0.04)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y, W: 1, H: r.H}, tint(tk.Primary, 0.16), 0)
		}).Children(func() {
		s.sidebarLaunch(c)
		layout.ScrollArea(c, layout.ScrollAreaProps{}, func() {
			ui.Column(c).FillWidth().Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(10, 18, 6, 18).Children(func() {
					ui.Box(c).Size(4, 4).Radius(2).Background(tk.Primary).Shrink(0)
					ui.Text(c, strings.ToUpper(s.tr(i18n.SidebarContents))).FontSize(7.5).LetterSpacing(2.4).
						Font(monoFont).TextColor(tk.TextTertiary).SingleLine()
				})
				s.sidebarTabs(c)
				s.sidebarSubpages(c)
			})
		}).Grow(1).Basis(0)
		s.sidebarFooter(c)
	})
}

// tabHeightKey 是一级标签行高动画的稳定键。
type tabHeightKey int

// 一级标签行的目标高度：常规 33、有二级菜单时未选中收缩到 25、悬停放大到 40。
const (
	tabHeight       = float32(33)
	tabShrunkHeight = float32(25)
	tabHoverHeight  = float32(40)
)

// tabHeightTarget 返回一级标签行的目标高度：出现二级菜单时未选中项收缩；悬停项放大。
func tabHeightTarget(hasSubpages, active, hovered bool) float32 {
	switch {
	case hovered:
		return tabHoverHeight
	case hasSubpages && !active:
		return tabShrunkHeight
	default:
		return tabHeight
	}
}

// tabHasSubpages 判断主标签是否有二级菜单。
func tabHasSubpages(tab Tab) bool { return len(navGroups(tab)) > 0 }

// sidebarTabs 绘制主标签导航。出现二级菜单时，未选中的一级标签收缩而选中项保持高度；
// 悬停的一级标签用弹簧放大；墨色胶囊按各行动画后的高度追踪选中项的位置与高度。
func (s *State) sidebarTabs(c *ui.Context) {
	active := 0
	for i, item := range tabCatalog {
		if item.tab == s.railTab() {
			active = i
			break
		}
	}
	tk := lobetheme.TokensOf(c)
	sub := tabHasSubpages(s.railTab())
	ui.Column(c).FillWidth().Padding(0, 10, 0, 10).Children(func() {
		tabs := ui.Column(c).FillWidth()
		heights := make([]float32, len(tabCatalog))
		for i := range tabCatalog {
			target := tabHeightTarget(sub, i == active, i == s.tabHover)
			heights[i] = tabs.AnimateTo(tabHeightKey(i), target, motion.TabSpring)
		}
		pillTop := float32(0)
		for i := 0; i < active; i++ {
			pillTop += heights[i]
		}
		pillH := heights[active]
		tabs = tabs.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X, Y: r.Y + pillTop, W: r.W, H: pillH}, tk.Primary, min(10, pillH/2))
		})
		hover := -1
		tabs.Children(func() {
			for i, item := range tabCatalog {
				if s.sidebarTabRow(c, item.tab, item.key, i, heights[i]) {
					hover = i
				}
			}
		})
		if hover != s.tabHover {
			s.tabHover = hover
			c.Invalidate()
		}
	})
}

// sidebarTabRow 绘制 01–05 编号主标签行；当前标签用主题底色文字，背景由滑动胶囊绘制。
// 返回该行当前是否被悬停，供父级决定下一帧的放大目标。
func (s *State) sidebarTabRow(c *ui.Context, tab Tab, label i18n.Key, index int, height float32) bool {
	tk := lobetheme.TokensOf(c)
	active := s.railTab() == tab
	b := ui.ButtonBase(c).Row().FillWidth().Height(height).Padding(0, 11, 0, 11).Gap(9).
		Radius(10).AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer).Transition(motion.Fade)
	weight := 500
	fgTarget, numTarget := tk.TextSecondary, tk.TextTertiary
	hovered := b.Hovered()
	switch {
	case active:
		fgTarget, numTarget, weight = tk.BgBase, tint(tk.BgBase, 0.55), 600
	case hovered:
		b = b.Background(tk.FillSecondary)
		fgTarget, numTarget = tk.Text, tk.TextSecondary
	}
	fg := b.AnimateColor("tab-fg", fgTarget, motion.Color)
	num := b.AnimateColor("tab-num", numTarget, motion.Color)
	b.Children(func() {
		ui.Text(c, fmt.Sprintf("%02d", index+1)).FontSize(7.5).LetterSpacing(0.6).Font(monoFont).
			TextColor(num).Width(14).SingleLine()
		ui.Text(c, s.tr(label)).FontSize(12.5).FontWeight(weight).LetterSpacing(0.2).
			TextColor(fg).SingleLine()
		if active {
			ui.Box(c).Grow(1).Basis(0)
			mark := ui.Box(c).Size(14, 14).Shrink(0)
			mark.Draw(func(p *ui.Painter, r ui.Rect) { drawGrassMark(p, r, tint(fg, 0.65)) })
		}
	})
	if b.Clicked() {
		s.SelectTab(tab)
	}
	return hovered
}

// sidebarSubpages 绘制当前主标签下的分组子页目录。
func (s *State) sidebarSubpages(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	ui.Column(c).Key(s.railTab()).FillWidth().Transition(motion.Subpage).Padding(0, 10, 0, 10).Children(func() {
		for _, group := range navGroups(s.railTab()) {
			visible := make([]Page, 0, len(group.pages))
			for _, p := range group.pages {
				if s.pageVisible(p) {
					visible = append(visible, p)
				}
			}
			if len(visible) == 0 {
				continue
			}
			if group.key != "" {
				ui.Text(c, strings.ToUpper(s.tr(group.key))).FontSize(7.5).LetterSpacing(1.8).Font(monoFont).
					TextColor(tk.TextTertiary).Padding(7, 10, 2, 10).SingleLine()
			}
			for _, p := range visible {
				s.sidebarSubRow(c, p)
			}
		}
	})
}

// sidebarSubRow 绘制一行子页目录；当前子页用主色文字与前导圆点标出。
func (s *State) sidebarSubRow(c *ui.Context, p Page) {
	tk := lobetheme.TokensOf(c)
	active := s.Page == p
	b := ui.ButtonBase(c).Row().FillWidth().Height(24).Padding(0, 10, 0, 15).Gap(7).
		Radius(8).AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer)
	weight := 400
	fgTarget, dotTarget := tk.TextSecondary, ui.Transparent
	switch {
	case active:
		fgTarget, dotTarget, weight = tk.PrimaryTextActive, tk.Primary, 600
	case b.Hovered():
		fgTarget = tk.Text
	}
	fg := b.AnimateColor("sub-fg", fgTarget, motion.Color)
	dot := b.AnimateColor("sub-dot", dotTarget, motion.Color)
	b.Children(func() {
		ui.Box(c).Size(3, 3).Radius(1.5).Background(dot).Shrink(0)
		ui.Text(c, s.tr(LabelKey(p))).FontSize(11.5).FontWeight(weight).TextColor(fg).SingleLine()
	})
	lift := float32(0)
	if b.Hovered() && !active {
		lift = 2
	}
	b = b.AnimatePose(ui.Pose{X: lift}, motion.Spring)
	if b.Clicked() {
		s.Select(p)
	}
}

// sidebarFooter 绘制侧栏底部：左下角常驻明暗切换按钮，右侧是版本号。
func (s *State) sidebarFooter(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Padding(9, 18, 11, 18).Children(func() {
		s.sidebarThemeToggle(c)
		ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
			mark := ui.Box(c).Size(14, 14).Shrink(0)
			mark.Draw(func(p *ui.Painter, r ui.Rect) { drawGrassMark(p, r, tk.Primary) })
			ui.Text(c, brandName+" "+s.versionText()).FontSize(7.5).LetterSpacing(1).Font(monoFont).
				TextColor(tk.TextTertiary).SingleLine()
		})
	})
}
