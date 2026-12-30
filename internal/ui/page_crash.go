package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/mc/launch/analysis"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// viewCrash 绘制崩溃分析页：崩溃摘要、原因与日志文件定位。
func (s *State) viewCrash(c *ui.Context) {
	if len(s.Crashes) == 0 {
		uiCard(c, s.tr(i18n.NavCrash), func() {
			uiHint(c, s.tr(i18n.CrashEmpty))
		})
		return
	}

	for _, crash := range s.Crashes {
		crash := crash
		uiCard(c, s.tr(i18n.NavCrash), func() {
			s.detailRow(c, i18n.CrashInstance, crash.Instance)
			s.detailRow(c, i18n.CrashAt, s.formatDateTime(time.Unix(crash.At, 0)))
			if crash.Cause != "" && crash.Cause != "unknown" {
				if title, ok := crashCauseTitleKey(crash.Cause); ok {
					s.detailRow(c, i18n.CrashCategory, s.tr(title))
				}
			}
			s.detailRow(c, i18n.CrashReason, crash.Reason)
			if advice, ok := crashAdviceKey(crash.Cause); ok {
				s.detailRow(c, i18n.CrashAdvice, s.tr(advice))
			}
			if len(crash.Evidence) > 0 {
				uiLabel(c, s.tr(i18n.CrashEvidence))
				ui.Column(c).FillWidth().Gap(2).Children(func() {
					limit := len(crash.Evidence)
					if limit > 10 {
						limit = 10
					}
					for _, ev := range crash.Evidence[:limit] {
						ui.Text(c, ev).FontSize(11).TextColor(lobetheme.TokensOf(c).TextSecondary).SingleLine()
					}
				})
			}
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				exportBtn := uiButtonSecondary(c, s.tr(i18n.ActionExportCrash))
				if exportBtn.Clicked() {
					s.exportCrash(crash)
				}
				if crash.LogPath != "" {
					btn := uiButtonSecondary(c, s.tr(i18n.ActionReveal))
					if btn.Clicked() {
						s.reveal(crash.LogPath)
					}
				}
				copyBtn := uiButtonSecondary(c, s.tr(i18n.ActionCopyCrash))
				if copyBtn.Clicked() {
					s.copyText(crashReportText(s, crash))
				}
			})
			if crash.LogPath != "" {
				s.detailRow(c, i18n.CrashLog, crash.LogPath)
			}
		})
	}
}

func crashCauseTitleKey(cause string) (i18n.Key, bool) {
	if !analysis.Known(analysis.Cause(cause)) {
		return "", false
	}
	return i18n.CrashCauseKey(cause), true
}

func crashAdviceKey(cause string) (i18n.Key, bool) {
	if cause == "" {
		return "", false
	}
	return i18n.CrashAdviceKey(analysis.AdviceFor(analysis.Cause(cause))), true
}

// exportCrash 选择保存路径并导出崩溃报告（.zip 结尾会同时打包日志摘录）。
func (s *State) exportCrash(crash CrashView) {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectSavePath == nil {
			return errActionUnavailable
		}
		defaultName := fmt.Sprintf("crash-%s-%d.txt", crash.Instance, crash.At)
		dest, err := s.Commands.SelectSavePath(ctx, defaultName)
		if err != nil || dest == "" {
			return err
		}
		s.spawn(func(ctx context.Context) error {
			if s.Commands.ExportCrashReport == nil {
				return errActionUnavailable
			}
			return s.Commands.ExportCrashReport(ctx, CrashReportRequest{
				Instance: crash.Instance, Reason: crash.Reason, At: crash.At,
				Cause: crash.Cause, Evidence: append([]string(nil), crash.Evidence...), LogPath: crash.LogPath,
			}, dest)
		}, nil)
		return nil
	})
}

func crashReportText(s *State, crash CrashView) string {
	lines := []string{
		s.tr(i18n.CrashInstance) + ": " + crash.Instance,
		s.tr(i18n.CrashAt) + ": " + s.formatDateTime(time.Unix(crash.At, 0)),
		s.tr(i18n.CrashReason) + ": " + crash.Reason,
	}
	if advice, ok := crashAdviceKey(crash.Cause); ok {
		lines = append(lines, s.tr(i18n.CrashAdvice)+": "+s.tr(advice))
	}
	if crash.LogPath != "" {
		lines = append(lines, s.tr(i18n.CrashLog)+": "+crash.LogPath)
	}
	if len(crash.Evidence) > 0 {
		lines = append(lines, s.tr(i18n.CrashEvidence)+":")
		lines = append(lines, crash.Evidence...)
	}
	return strings.Join(lines, "\n")
}
