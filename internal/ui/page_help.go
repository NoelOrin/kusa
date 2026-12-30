package ui

import (
	"github.com/egoist/mygo/ui"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

const (
	kusaProjectURL = "https://github.com/NoelOrin/kusa"
	kusaIssuesURL  = kusaProjectURL + "/issues"
)

type helpLink struct {
	title i18n.Key
	url   string
}

// helpLinks 返回帮助页展示的真实项目与反馈链接。
func helpLinks() []helpLink {
	return []helpLink{
		{i18n.HelpProject, kusaProjectURL},
		{i18n.HelpFeedback, kusaIssuesURL},
	}
}

// viewHelp 绘制帮助页：静态说明与真实项目/反馈链接。
func (s *State) viewHelp(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	sections := []struct {
		title i18n.Key
		body  i18n.Key
	}{
		{i18n.HelpAbout, i18n.HelpAboutBody},
		{i18n.HelpShortcuts, i18n.HelpShortcutsBody},
		{i18n.HelpResources, i18n.HelpResourcesBody},
	}
	for _, section := range sections {
		uiCard(c, s.tr(section.title), func() {
			uiValue(c, s.tr(section.body))
			if section.title != i18n.HelpResources {
				return
			}
			for _, link := range helpLinks() {
				uiDivider(c)
				ui.Text(c, s.tr(link.title)).FontSize(12).FontWeight(600).TextColor(tk.Text)
				ui.Text(c, link.url).FontSize(11.5).TextColor(tk.TextSecondary).SingleLine()
				ui.Row(c).FillWidth().Gap(8).Children(func() {
					open := uiButtonSecondary(c, s.tr(i18n.ActionOpenLink))
					if open.Clicked() {
						s.openURL(link.url)
					}
					copied := uiButtonSecondary(c, s.tr(i18n.ActionCopyLink))
					if copied.Clicked() {
						s.copyText(link.url)
					}
				})
			}
		})
	}
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		brandSeal(c, 22)
		uiHint(c, s.tr(i18n.AppTitle)+" v0.1.0")
	})
}
