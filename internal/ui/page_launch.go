package ui

import (
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// sidebarLaunch 绘制侧栏顶部常驻的紧凑启动卡：当前实例（点击进入实例选择）与启动按钮；
// 左上角账号头像仍可进入账号页。所有页面保持同一高度，切换标签时不移动。
func (s *State) sidebarLaunch(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	fg := tk.PrimaryForeground
	ui.Column(c).FillWidth().Padding(8, 12, 2, 12).Children(func() {
		card := ui.Column(c).FillWidth().Background(tk.Primary).Radius(16).
			Padding(10, 10, 10, 10).Gap(8).Transition(motion.Grow).
			Shadow(0, 10, 22, -10, tint(tk.Primary, 0.38)).Border(1, tint(fg, 0.14))
		card.
			Draw(func(p *ui.Painter, r ui.Rect) {
				drawGrassTuft(p, ui.Rect{X: r.X + r.W - 52, Y: r.Y + 2, W: 42, H: 42}, tint(fg, 0.10))
			}).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				acc := ui.ButtonBase(c).Row().Size(26, 26).Radius(13).AlignItems(ui.Center).
					Justify(ui.Center).Background(tint(fg, 0.2)).Cursor(ui.CursorPointer).
					Transition(motion.Fade)
				if acc.Hovered() {
					acc = acc.Background(tint(fg, 0.3))
				}
				acc.Children(func() {
					ui.Text(c, firstRune(s.AccountName)).FontSize(11).FontWeight(700).
						TextColor(fg)
				})
				if acc.Clicked() {
					s.Select(PageAccounts)
				}

				title := s.tr(i18n.SetupInstance)
				name := s.tr(i18n.SetupNoInstance)
				if inst, ok := s.selectedInstanceView(); ok {
					name = inst.Name
					if line := instanceVersionLine(inst); line != "" {
						title += " · " + line
					}
				}
				instBtn := ui.ButtonBase(c).Row().Grow(1).Basis(0).AlignItems(ui.Center).Gap(6).
					Padding(2, 4, 2, 4).Radius(8).Cursor(ui.CursorPointer).Transition(motion.Fade)
				if instBtn.Hovered() {
					instBtn = instBtn.Background(tint(fg, 0.12))
				}
				instBtn.Children(func() {
					ui.Column(c).Grow(1).Basis(0).Gap(0).Children(func() {
						ui.Text(c, title).FontSize(8.5).TextColor(tint(fg, 0.65)).SingleLine()
						ui.Text(c, name).FontSize(12).FontWeight(600).
							TextColor(fg).SingleLine()
					})
					ui.Icon(c, lucide.ChevronRight()).FontSize(13).TextColor(tint(fg, 0.6))
				})
				if instBtn.Clicked() {
					s.Select(PageInstances)
				}
			})

			s.sidebarLaunchButton(c)

			if p := s.activeProgress(); p.Name != "" {
				bar := ui.Box(c).FillWidth().Height(4).Radius(2).Clip()
				trackColor := tint(fg, 0.25)
				bar.Draw(func(p *ui.Painter, r ui.Rect) { drawSegmentedBar(p, r, trackColor) })
				bar.Children(func() {
					fill := ui.Box(c).Height(4).WidthPercent(p.Percent() * 100).Transition(motion.Progress)
					fillColor := fg
					fill.Draw(func(p *ui.Painter, r ui.Rect) { drawSegmentedBar(p, r, fillColor) })
				})
			}
		})
	})
}

// sidebarLaunchButton 绘制启动卡里的白色胶囊按钮：墨色圆形播放图标 + 启动或下载标签。
func (s *State) sidebarLaunchButton(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	label := s.tr(i18n.ActionLaunch)
	if len(s.Instances) == 0 {
		label = s.tr(i18n.ActionDownloadGame)
	}
	b := ui.ButtonBase(c).Row().FillWidth().Height(34).Padding(3, 12, 3, 3).Gap(7).
		Radius(999).Background(tk.BgBase).AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Transition(motion.Fade)
	hovered := b.Hovered()
	if hovered {
		b = b.Background(tk.FillTertiary)
	}
	b.Children(func() {
		ico := ui.Pose{}
		if hovered {
			ico.Scale = 1.08
		}
		ui.Row(c).Size(28, 28).AlignItems(ui.Center).Justify(ui.Center).Radius(14).
			Background(tk.Text).Shrink(0).AnimatePose(ico, motion.Spring).Children(func() {
			play := ui.Box(c).Size(8, 14).Shrink(0)
			play.Draw(func(p *ui.Painter, r ui.Rect) { drawPixelBitmap(p, r, pixelPlayGlyph, tk.BgBase) })
		})
		ui.Text(c, label).FontSize(11).FontWeight(700).LetterSpacing(0.3).
			TextColor(tk.Text).SingleLine()
	})
	if b.Clicked() {
		if len(s.Instances) == 0 {
			s.SelectTab(TabDownload)
		} else {
			s.launchSelected()
		}
	}
	motion.Pressable(b)
}

// activeProgress 返回当前正在进行的安装或下载进度；安装优先。
func (s *State) activeProgress() ProgressView {
	if s.Installs.Name != "" {
		return s.Installs
	}
	return s.Downloads
}

// viewLaunch 绘制启动页：账号/皮肤/启动阶段 + 按主页预设与开关渲染的卡片。
func (s *State) viewLaunch(c *ui.Context) {
	s.ensureSkinImage()
	s.viewLaunchAccountCard(c)
	preset := s.Settings.HomepagePreset
	if preset == "custom" {
		s.viewLaunchCustomHomepage(c)
		return
	}
	if preset == "news" && s.homepageCardVisible("announcement") {
		s.viewLaunchAnnouncementCard(c)
	}
	if s.homepageCardVisible("continue") {
		s.viewLaunchContinueCard(c)
	}
	if s.homepageCardVisible("recent") {
		s.viewLaunchRecentCard(c)
	}
	if preset != "news" && s.homepageCardVisible("announcement") {
		s.viewLaunchAnnouncementCard(c)
	}
	if s.homepageCardVisible("update") {
		s.viewLaunchUpdateCard(c)
	}
	if s.homepageCardVisible("tips") {
		s.viewLaunchTipsCard(c)
	}
	if s.homepageCardVisible("logs") {
		s.viewLaunchLogsCard(c)
	}
}

// tailLines 返回末尾最多 n 行日志的副本。
func tailLines(lines []LogLine, n int) []LogLine {
	if n > 0 && len(lines) > n {
		return append([]LogLine(nil), lines[len(lines)-n:]...)
	}
	return append([]LogLine(nil), lines...)
}
