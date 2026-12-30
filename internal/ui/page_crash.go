package ui

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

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
			s.detailRow(c, i18n.CrashAt, formatCrashTime(crash.At))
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
	switch cause {
	case "out_of_memory":
		return i18n.CrashCauseOutOfMemory, true
	case "unsupported_class_version":
		return i18n.CrashCauseJavaVersion, true
	case "missing_library":
		return i18n.CrashCauseMissingLibrary, true
	case "native_library":
		return i18n.CrashCauseNativeLibrary, true
	case "mod_conflict":
		return i18n.CrashCauseModConflict, true
	case "auth_expired":
		return i18n.CrashCauseAuth, true
	case "corrupt_world":
		return i18n.CrashCauseWorld, true
	}
	return "", false
}

func crashAdviceKey(cause string) (i18n.Key, bool) {
	switch cause {
	case "out_of_memory":
		return i18n.CrashAdviceOutOfMemory, true
	case "unsupported_class_version":
		return i18n.CrashAdviceJavaVersion, true
	case "missing_library":
		return i18n.CrashAdviceMissingLibrary, true
	case "native_library":
		return i18n.CrashAdviceNativeLibrary, true
	case "mod_conflict":
		return i18n.CrashAdviceModConflict, true
	case "auth_expired":
		return i18n.CrashAdviceAuth, true
	case "corrupt_world":
		return i18n.CrashAdviceWorld, true
	default:
		return i18n.CrashAdviceUnknown, true
	}
}

func crashReportText(s *State, crash CrashView) string {
	lines := []string{
		s.tr(i18n.CrashInstance) + ": " + crash.Instance,
		s.tr(i18n.CrashAt) + ": " + formatCrashTime(crash.At),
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

// formatCrashTime 把 Unix 秒时间戳格式化为本地时间文本。
func formatCrashTime(at int64) string {
	return time.Unix(at, 0).Format("2006-01-02 15:04:05")
}
