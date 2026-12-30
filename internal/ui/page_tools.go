package ui

import (
	"github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// ServerDraft 是联机页的添加服务器草稿。
type ServerDraft struct {
	// Name 是服务器显示名。
	Name string
	// Addr 是服务器地址。
	Addr string
}

// viewMultiplayer 绘制联机页：当前以「开发中」占位组件呈现，联机功能后续在此接入。
func (s *State) viewMultiplayer(c *ui.Context) {
	uiDeveloping(c, s.tr(i18n.MultiplayerDeveloping), s.tr(i18n.MultiplayerDevelopingHint))
}

// viewToolsTest 绘制百宝箱：清理残留进程与崩溃分析入口。
func (s *State) viewToolsTest(c *ui.Context) {
	uiCard(c, s.tr(i18n.ToolsTestTitle), func() {
		uiHint(c, s.tr(i18n.ToolsCleanHint))
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			clean := uiButton(c, s.tr(i18n.ActionClean), 32)
			if clean.Clicked() {
				s.cleanProcesses()
			}
			crash := uiButtonSecondary(c, s.tr(i18n.ActionCrashAnalysis))
			if crash.Clicked() {
				s.Select(PageCrash)
			}
			tasks := uiButtonSecondary(c, s.tr(i18n.NavTasks))
			if tasks.Clicked() {
				s.Select(PageTasks)
			}
		})
	})
}
