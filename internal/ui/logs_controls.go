package ui

import (
	"context"
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// logLevelOrder 是日志级别过滤按钮的固定顺序（从高到低）。
var logLevelOrder = []string{"FATAL", "ERROR", "WARN", "INFO", "DEBUG", "TRACE"}

// logLevelSelected 判断某个级别是否在过滤集合内；level 为空表示「全部」。
func (s *State) logLevelSelected(level string) bool {
	if level == "" {
		return len(s.LogLevels) == 0
	}
	return s.LogLevels[level]
}

// toggleLogLevel 切换一个日志级别；level 为空时清空过滤（显示全部）。
func (s *State) toggleLogLevel(level string) {
	if level == "" {
		s.LogLevels = map[string]bool{}
		return
	}
	if s.LogLevels == nil {
		s.LogLevels = map[string]bool{}
	}
	if s.LogLevels[level] {
		delete(s.LogLevels, level)
		return
	}
	s.LogLevels[level] = true
}

// logLevelChips 绘制日志级别过滤行。
func (s *State) logLevelChips(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		uiLabel(c, s.tr(i18n.LogsLevelFilter))
		ui.Row(c).FillWidth().Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
			draw := func(level, label string) {
				active := s.logLevelSelected(level)
				textColor := tk.TextSecondary
				bg := tk.FillTertiary
				if active {
					textColor = tk.PrimaryForeground
					bg = tk.Primary
				}
				b := ui.ButtonBase(c).Row().Height(26).Padding(0, 10, 0, 10).Radius(999).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(bg)
				b.Children(func() {
					ui.Text(c, label).FontSize(10.5).FontWeight(600).TextColor(textColor)
				})
				if b.Clicked() {
					s.toggleLogLevel(level)
				}
			}
			draw("", s.tr(i18n.LogsLevelAll))
			for _, level := range logLevelOrder {
				draw(level, level)
			}
		})
	})
}

// logSettingsRow 绘制日志缓冲与磁盘保留策略设置。
func (s *State) logSettingsRow(c *ui.Context) {
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.LogsMaxLines))
				field.InputNumber(c, &s.LogMaxDraft, field.InputNumberProps{
					Variant: field.InputFilled, Min: 0, Max: 1000000, Step: 100, Precision: 0,
				}).FillWidth()
			})
			apply := uiButtonSecondary(c, s.tr(i18n.ActionApply))
			if apply.Clicked() {
				s.applyLogSettings()
			}
		})
		s.switchRow(c, &s.SettingsDraft.LogDebug, i18n.SettingsLogDebug)
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			s.numberField(c, i18n.SettingsLogRetainDays, &s.SettingsDraft.LogRetainDays, 0, 365, 1)
			s.numberField(c, i18n.SettingsLogMaxSizeMB, &s.SettingsDraft.LogMaxSizeMB, 0, 4096, 16)
		})
		uiHint(c, s.tr(i18n.LogsMaxLinesHint))
	})
}

// applyLogSettings 把日志草稿写回配置并调整当前日志缓冲容量。
func (s *State) applyLogSettings() {
	value := int(math.Round(s.LogMaxDraft))
	if value < 0 {
		value = 0
	}
	view := s.Settings
	view.MaxLogLines = value
	view.LogDebug = s.SettingsDraft.LogDebug
	view.LogRetainDays = int(math.Round(s.SettingsDraft.LogRetainDays))
	view.LogMaxSizeMB = int(math.Round(s.SettingsDraft.LogMaxSizeMB))
	s.spawn(func(ctx context.Context) error {
		if s.Commands.SaveSettings == nil {
			return errActionUnavailable
		}
		return s.Commands.SaveSettings(ctx, view)
	}, func(err error) {
		if err != nil {
			return
		}
		s.Settings = view
		s.SettingsDraft = draftFromSettings(view)
		s.LogMaxLines = value
		s.logMaxSeen = value
		if s.logs != nil {
			s.logs.Resize(value)
		}
	})
}

// sessionsCard 绘制运行中游戏会话列表与进程/运行栈操作。
func (s *State) sessionsCard(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	uiCard(c, s.tr(i18n.SessionsTitle), func() {
		if len(s.Sessions) == 0 {
			uiHint(c, s.tr(i18n.SessionsEmpty))
			return
		}
		for _, sess := range s.Sessions {
			sess := sess
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
					ui.Text(c, sess.Instance).FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine()
					ui.Text(c, fmt.Sprintf("PID %d · %s", sess.PID, s.sessionStateLabel(sess.State))).
						FontSize(11.5).TextColor(tk.TextTertiary).SingleLine()
				})
				end := uiButtonSecondary(c, s.tr(i18n.ActionEndProcess))
				if end.Clicked() {
					s.endSession(sess.Instance, false)
				}
				force := uiButtonSecondary(c, s.tr(i18n.ActionForceEnd))
				if force.Clicked() {
					s.endSession(sess.Instance, true)
				}
				stack := uiButtonSecondary(c, s.tr(i18n.ActionExportStack))
				if stack.Clicked() {
					s.exportStack(sess.Instance)
				}
			})
		}
	})
}

// sessionStateLabel 返回会话状态文案。
func (s *State) sessionStateLabel(state string) string {
	switch state {
	case "starting":
		return s.tr(i18n.SessionStateStarting)
	case "running":
		return s.tr(i18n.SessionStateRunning)
	default:
		return state
	}
}

// endSession 结束或强制结束指定实例的游戏会话。
func (s *State) endSession(instance string, force bool) {
	delete(s.LaunchStages, instance)
	s.spawn(func(ctx context.Context) error {
		fn := s.Commands.CancelLaunch
		if force {
			fn = s.Commands.KillLaunch
		}
		if fn == nil {
			return errActionUnavailable
		}
		return fn(ctx, instance)
	}, nil)
}

// exportStack 选择保存路径并导出指定实例的运行栈。
func (s *State) exportStack(instance string) {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectSavePath == nil {
			return errActionUnavailable
		}
		dest, err := s.Commands.SelectSavePath(ctx, instance+"-stack.txt")
		if err != nil || dest == "" {
			return err
		}
		s.spawn(func(ctx context.Context) error {
			if s.Commands.ExportStack == nil {
				return errActionUnavailable
			}
			return s.Commands.ExportStack(ctx, instance, dest)
		}, nil)
		return nil
	})
}
