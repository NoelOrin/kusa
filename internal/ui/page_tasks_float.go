package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"
)

// floatingTasksButton 在右下角显示正在运行的任务入口。
func (s *State) floatingTasksButton(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	b := ui.ButtonBase(c).Row().Absolute().Right(18).Bottom(16).ZIndex(5).
		Height(34).PaddingX(12).Radius(999).Gap(6).AlignItems(ui.Center).
		Background(tk.Primary).Cursor(ui.CursorPointer)
	if b.Hovered() {
		b = b.Background(tk.PrimaryHover)
	}
	b.Children(func() {
		ui.Icon(c, lucide.Download()).FontSize(16).TextColor(tk.PrimaryForeground)
		label := fmt.Sprintf("%d", s.Tasks.Active)
		for _, task := range s.Tasks.Tasks {
			if task.Status == "running" && task.Total > 0 {
				percent := float64(task.Done) / float64(task.Total) * 100
				label = fmt.Sprintf("%.0f%%", percent)
				break
			}
		}
		ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(tk.PrimaryForeground)
	})
	if b.Clicked() {
		s.Select(PageTasks)
	}
}
