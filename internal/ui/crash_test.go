package ui

import (
	"context"
	"testing"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/mc/launch/analysis"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func TestCrashCopyCoversEveryCauseInBothLanguages(t *testing.T) {
	for _, lang := range []string{i18n.LangChinese, i18n.LangEnglish} {
		tr := i18n.New(lang)
		for _, cause := range analysis.Causes() {
			id := string(cause)
			title := tr.T(i18n.CrashCauseKey(id))
			if title == "" || title == string(i18n.CrashCauseKey(id)) {
				t.Fatalf("语言 %s 缺少原因标题: %s", lang, id)
			}
			adviceID := analysis.AdviceFor(cause)
			adv := tr.T(i18n.CrashAdviceKey(adviceID))
			if adv == "" || adv == string(i18n.CrashAdviceKey(adviceID)) {
				t.Fatalf("语言 %s 缺少建议文案: %s -> %s", lang, id, adviceID)
			}
		}
	}
}

func TestLaunchCrashShowsModalAndNavigates(t *testing.T) {
	s := testState(PageLaunch)
	s.applyEvent(event.Envelope{Topic: event.TopicLaunchExit, Payload: event.LaunchExit{
		Instance: "survival", Code: 1, Err: "out_of_memory", At: 1700000000,
		Cause: string(analysis.CauseOutOfMemory), Evidence: []string{"java.lang.OutOfMemoryError: Java heap space"}, LogPath: "/logs/session.log",
	}})
	if s.confirm == nil || s.confirm.Title != s.tr(i18n.CrashDialogTitle) {
		t.Fatalf("崩溃后应弹出崩溃弹窗: %+v", s.confirm)
	}
	if !s.confirmAccept() {
		t.Fatal("确认崩溃弹窗失败")
	}
	if s.Page != PageCrash {
		t.Fatalf("确认崩溃弹窗后页面 = %v, want PageCrash", s.Page)
	}
}

func TestLaunchCrashUnknownOrDisabledDoesNotShowModal(t *testing.T) {
	s := testState(PageLaunch)
	s.applyEvent(event.Envelope{Topic: event.TopicLaunchExit, Payload: event.LaunchExit{
		Instance: "survival", Code: 1, Err: "unknown", At: 1700000000, Cause: "unknown",
	}})
	if s.confirm != nil {
		t.Fatalf("未知原因不应弹崩溃弹窗: %+v", s.confirm)
	}
	s.Settings.DisableCrashAnalysis = true
	s.applyEvent(event.Envelope{Topic: event.TopicLaunchExit, Payload: event.LaunchExit{
		Instance: "survival", Code: 1, Err: "oom", At: 1700000000, Cause: string(analysis.CauseOutOfMemory),
	}})
	if s.confirm != nil {
		t.Fatalf("禁用自动分析后不应弹崩溃弹窗: %+v", s.confirm)
	}
}

func TestExportCrashCallsCommandWithRequest(t *testing.T) {
	s := testState(PageCrash)
	s.Crashes = []CrashView{{At: 1700000000, Instance: "survival", Reason: "oom", Cause: "out_of_memory", Evidence: []string{"ev"}, LogPath: "/logs/x.log"}}
	s.Commands.SelectSavePath = func(ctx context.Context, defaultName string) (string, error) {
		if defaultName != "crash-survival-1700000000.txt" {
			t.Errorf("默认崩溃报告文件名 = %q", defaultName)
		}
		return "/tmp/crash.txt", nil
	}
	var got CrashReportRequest
	var dest string
	s.Commands.ExportCrashReport = func(ctx context.Context, req CrashReportRequest, d string) error {
		got, dest = req, d
		return nil
	}
	s.exportCrash(s.Crashes[0])
	waitUI(t, s, func() bool { return dest != "" })
	if got.Instance != "survival" || got.Cause != "out_of_memory" || got.Reason != "oom" || len(got.Evidence) != 1 || dest != "/tmp/crash.txt" {
		t.Fatalf("导出请求 = %+v dest=%q", got, dest)
	}
}
