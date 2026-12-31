package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// viewLogs 绘制实时日志辅助页。
func (s *State) viewLogs(c *ui.Context) {
	s.viewLogContent(c)
}

// viewLogContent 绘制日志内容，供「实时日志」与设置里的「查看日志」共用。
func (s *State) viewLogContent(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	title := i18n.NavLogs
	if s.Page == PageSetupLog {
		title = i18n.SetupLogTitle
	}

	uiCard(c, s.tr(title), func() {
		s.formField(c, i18n.LogsFilter, func() {
			field.Input(c, &s.LogFilter, field.InputProps{Variant: field.InputFilled,
				Placeholder: s.tr(i18n.LogsFilterPlaceholder),
			})
		})
		s.logLevelChips(c)
		s.logSettingsRow(c)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.LogsExportPath))
				field.Input(c, &s.LogExportPath, field.InputProps{Variant: field.InputFilled,
					Placeholder: s.tr(i18n.LogsExportPlaceholder),
				})
			})
			choose := uiButtonSecondary(c, s.tr(i18n.ActionChooseFile))
			if choose.Clicked() {
				s.chooseLogExportPath()
			}
			exportBtn := uiButton(c, s.tr(i18n.ActionExport), 32)
			if exportBtn.Clicked() {
				s.exportLogs()
			}
		})
	})

	if s.Page == PageLogs {
		s.sessionsCard(c)
	}

	uiCard(c, s.tr(i18n.LaunchLogTitle), func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			clearBtn := uiButtonSecondary(c, s.tr(i18n.ActionClearLogs))
			if clearBtn.Clicked() {
				s.clearLogs()
			}
			pauseLabel := i18n.ActionPauseLogs
			if s.LogPaused {
				pauseLabel = i18n.ActionResumeLogs
			}
			pauseBtn := uiButtonSecondary(c, s.tr(pauseLabel))
			if pauseBtn.Clicked() {
				s.toggleLogPause()
			}
			copyFilter := uiButtonSecondary(c, s.tr(i18n.ActionCopyFilteredLogs))
			if copyFilter.Clicked() {
				s.copyFilteredLogs()
			}
			copyRecent := uiButtonSecondary(c, s.tr(i18n.ActionCopyRecentLogs))
			if copyRecent.Clicked() {
				s.copyRecentLogs()
			}
		})
		uiHint(c, s.tr(i18n.LogsBufferHint))
		if drops := s.DroppedEvents(); drops > 0 {
			uiHint(c, fmt.Sprintf(s.tr(i18n.LogsDroppedHint), drops))
		}
		lines := s.filteredLogs()
		if len(lines) == 0 {
			uiHint(c, s.tr(i18n.LogsEmpty))
			return
		}
		ui.Column(c).FillWidth().Gap(3).Children(func() {
			for _, line := range lines {
				ui.Text(c, fmt.Sprintf("%d  %s", line.Seq, line.Line)).FontSize(12).
					TextColor(tk.TextSecondary).SingleLine()
			}
		})
	})

	if s.Page == PageLogs && len(s.Crashes) > 0 {
		uiCard(c, s.tr(i18n.NavCrash), func() {
			link := uiLinkButton(c, s.tr(i18n.ActionCrashAnalysis))
			if link.Clicked() {
				s.Select(PageCrash)
			}
		})
	}
}

// filteredLogs 返回按关键字过滤后的日志副本；日志缓冲为空时退回最近日志快照。
func (s *State) filteredLogs() []LogLine {
	var all []LogLine
	if s.LogPaused {
		all = append([]LogLine(nil), s.pausedLogs...)
	} else {
		all = s.logs.Lines()
		if len(all) == 0 && len(s.RecentLog) > 0 {
			all = append([]LogLine(nil), s.RecentLog...)
		}
	}
	return filterLogLinesByLevel(all, s.LogFilter, s.LogLevels)
}

// filterLogLinesByLevel 先按关键词/实例过滤，再按启用的日志级别过滤。
// levels 为空表示不过滤级别；Level 为空的行按 INFO 处理。
func filterLogLinesByLevel(all []LogLine, keyword string, levels map[string]bool) []LogLine {
	out := filterLogLines(all, keyword)
	if len(levels) == 0 {
		return out
	}
	kept := out[:0]
	for _, line := range out {
		level := strings.ToUpper(strings.TrimSpace(line.Level))
		if level == "" {
			level = "INFO"
		}
		if levels[level] {
			kept = append(kept, line)
		}
	}
	return kept
}

func filterLogLines(all []LogLine, keyword string) []LogLine {
	filter := strings.ToLower(strings.TrimSpace(keyword))
	if filter == "" {
		return append([]LogLine(nil), all...)
	}
	out := make([]LogLine, 0, len(all))
	for _, line := range all {
		if strings.Contains(strings.ToLower(line.Line), filter) ||
			strings.Contains(strings.ToLower(line.Instance), filter) {
			out = append(out, line)
		}
	}
	return out
}

// clearLogs 清空本次会话内存中的日志缓冲与最近日志快照（不影响磁盘日志文件与导出）。
func (s *State) clearLogs() {
	if s.logs != nil {
		s.logs.Clear()
	}
	s.RecentLog = nil
	s.pausedLogs = nil
}

// toggleLogPause 切换暂停/继续跟随；暂停期间日志继续写入缓冲，恢复后立即追上最新内容。
func (s *State) toggleLogPause() {
	if s.LogPaused {
		s.LogPaused = false
		s.pausedLogs = nil
		return
	}
	all := s.logs.Lines()
	if len(all) == 0 {
		all = append([]LogLine(nil), s.RecentLog...)
	}
	s.pausedLogs = all
	s.LogPaused = true
}

func formatLogLines(lines []LogLine) string {
	out := make([]string, len(lines))
	for i, ln := range lines {
		out[i] = ln.Line
	}
	return strings.Join(out, "\n")
}

// copyFilteredLogs 复制当前过滤条件下的全部可见行。
func (s *State) copyFilteredLogs() {
	s.copyText(formatLogLines(s.filteredLogs()))
}

// copyRecentLogs 复制过滤后的最近 200 行日志。
func (s *State) copyRecentLogs() {
	lines := s.filteredLogs()
	const recentCopyLimit = 200
	if len(lines) > recentCopyLimit {
		lines = lines[len(lines)-recentCopyLimit:]
	}
	s.copyText(formatLogLines(lines))
}
