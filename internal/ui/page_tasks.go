package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// viewTasks 绘制任务管理页：下载速度、活动连接与任务列表。
func (s *State) viewTasks(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	uiCard(c, s.tr(i18n.TasksSpeedTitle), func() {
		s.detailRow(c, i18n.TasksSpeed, formatBytes(s.Tasks.SpeedBPS)+"/s")
		s.detailRow(c, i18n.TasksConnections, fmt.Sprintf("%d", s.Tasks.ActiveConnections))
		s.detailRow(c, i18n.TasksActive, fmt.Sprintf("%d", s.Tasks.Active))
	})
	uiCard(c, s.tr(i18n.TasksTitle), func() {
		if len(s.Tasks.Tasks) == 0 {
			uiHint(c, s.tr(i18n.TasksEmpty))
			return
		}
		for _, task := range s.Tasks.Tasks {
			task := task
			status := s.taskStatusLabel(task.Status)
			ui.Column(c).FillWidth().Gap(3).Padding(9, 11, 9, 11).Radius(12).Background(tk.FillTertiary).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, task.Name).FontSize(13).FontWeight(600).TextColor(tk.Text).Grow(1).Basis(0).SingleLine()
					ui.Text(c, status).FontSize(12).TextColor(tk.Primary).SingleLine()
					if task.CanCancel {
						if btn := uiButtonSecondary(c, s.tr(i18n.ActionCancel)); btn.Clicked() {
							s.cancelTask(task.ID)
						}
					}
					if task.CanRetry {
						if btn := uiButtonSecondary(c, s.tr(i18n.ActionRetry)); btn.Clicked() {
							s.retryTask(task.ID)
						}
					}
				})
				meta := task.Step
				if task.Total > 0 {
					meta += fmt.Sprintf(" · %.0f%%", float64(task.Done)/float64(task.Total)*100)
				}
				if task.SpeedBPS > 0 {
					meta += " · " + formatBytes(int64(task.SpeedBPS)) + "/s"
				}
				if task.Err != "" {
					meta += " · " + task.Err
				}
				if meta != "" {
					ui.Text(c, meta).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
				}
				if task.Status == "running" && task.Total > 0 {
					uiProgressBar(c, float32(task.Done)/float32(task.Total))
				}
			})
		}
	})
}

// taskStatusLabel 把任务状态转成界面文案。
func (s *State) taskStatusLabel(status string) string {
	switch status {
	case "running":
		return s.tr(i18n.TaskStatusRunning)
	case "failed":
		return s.tr(i18n.TaskStatusFailed)
	case "canceled":
		return s.tr(i18n.TaskStatusCanceled)
	default:
		return s.tr(i18n.TaskStatusDone)
	}
}
