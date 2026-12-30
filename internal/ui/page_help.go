package ui

import (
	"strings"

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

// viewHelp 绘制帮助页：内置主题文本与真实项目/反馈链接。
func (s *State) viewHelp(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	for _, id := range i18n.HelpTopicIDs() {
		id := id
		uiCard(c, s.tr(i18n.HelpTopicTitleKey(id)), func() {
			for _, line := range strings.Split(s.tr(i18n.HelpTopicBodyKey(id)), "\n") {
				ui.Text(c, line).FontSize(12.5).LineHeight(1.7).TextColor(tk.TextSecondary)
			}
		})
	}
	uiCard(c, s.tr(i18n.HelpResources), func() {
		uiValue(c, s.tr(i18n.HelpResourcesBody))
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
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		brandSeal(c, 22)
		uiHint(c, s.tr(i18n.AppTitle)+" "+s.versionText())
	})
}
