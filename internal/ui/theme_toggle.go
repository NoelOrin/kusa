package ui

import (
	"context"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/theme"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// toggleThemeMode 在浅色与暗色之间切换当前主题；由 app 持久化并广播配置变更。
func (s *State) toggleThemeMode() {
	target := theme.ModeDark
	if s.Theme != nil && s.Theme.Mode() == theme.ModeDark {
		target = theme.ModeLight
	}
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SetThemeMode == nil {
			return errActionUnavailable
		}
		return s.Commands.SetThemeMode(ctx, string(target))
	})
}

// sidebarThemeToggle 绘制侧栏左下角常驻的明暗切换按钮：浅色时月亮+“暗色”，暗色时太阳+“浅色”。
func (s *State) sidebarThemeToggle(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	dark := s.Theme != nil && s.Theme.Mode() == theme.ModeDark
	icon, label := lucide.Moon(), i18n.ThemeToggleDark
	if dark {
		icon, label = lucide.Sun(), i18n.ThemeToggleLight
	}
	b := ui.ButtonBase(c).Row().Height(26).Padding(0, 9, 0, 9).Gap(5).Radius(999).
		Background(tk.FillTertiary).AlignItems(ui.Center).Cursor(ui.CursorPointer).Transition(motion.Fade)
	iconColor, textColor := tk.TextSecondary, tk.TextSecondary
	if b.Hovered() {
		b = b.Background(tk.FillSecondary)
		iconColor, textColor = tk.Text, tk.Text
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(11).TextColor(iconColor)
		ui.Text(c, s.tr(label)).FontSize(10).FontWeight(600).TextColor(textColor).SingleLine()
	})
	if b.Clicked() {
		s.toggleThemeMode()
	}
	motion.Pressable(b)
}
