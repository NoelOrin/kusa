package ui

import (
	"context"
	"strings"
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
	if s.confirm.Level != NoticeError || s.confirm.Danger {
		t.Fatalf("崩溃弹窗分级 = %+v", s.confirm)
	}
	if !s.confirmAccept() {
		t.Fatal("确认崩溃弹窗失败")
	}
	if s.Page != PageCrash {
		t.Fatalf("确认崩溃弹窗后页面 = %v, want PageCrash", s.Page)
	}
}

func TestLaunchCrashUnknownShowsModalAndDisabledDoesNot(t *testing.T) {
	s := testState(PageLaunch)
	s.applyEvent(event.Envelope{Topic: event.TopicLaunchExit, Payload: event.LaunchExit{
		Instance: "survival", Code: 1, Err: "unknown", At: 1700000000, Cause: "unknown",
	}})
	if s.confirm == nil {
		t.Fatal("未知原因应弹崩溃弹窗")
	}
	if !strings.Contains(s.confirm.Body, "unknown") {
		t.Fatalf("未知原因弹窗正文缺少原因摘要: %+v", s.confirm)
	}
	s.confirmCancel()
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
	s.Crashes = []CrashView{{At: 1700000000, Instance: "survival", Reason: "oom", Cause: "out_of_memory", Evidence: []string{"ev"}, LogPath: "/logs/x.log", CrashReportPath: "/logs/crash-1.txt"}}
	var got CrashReportRequest
	s.Commands.ExportCrashReport = func(ctx context.Context, req CrashReportRequest) (string, error) {
		got = req
		return "/logs/crash-survival-1700000000.txt", nil
	}
	s.exportCrash(s.Crashes[0])
	waitUI(t, s, func() bool { return s.confirm != nil })
	if got.Instance != "survival" || got.Cause != "out_of_memory" || got.Reason != "oom" || len(got.Evidence) != 1 || got.CrashReportPath != "/logs/crash-1.txt" {
		t.Fatalf("导出请求 = %+v", got)
	}
	if s.confirm.Level != NoticeSuccess {
		t.Fatalf("导出完成弹窗分级 = %+v", s.confirm)
	}
}

func TestCrashDialogQuickActionsCopyAndExport(t *testing.T) {
	s := testState(PageLaunch)
	var copied, exported CrashReportRequest
	s.Commands.CopyCrashReport = func(ctx context.Context, req CrashReportRequest) error {
		copied = req
		return nil
	}
	s.Commands.ExportCrashReport = func(ctx context.Context, req CrashReportRequest) (string, error) {
		exported = req
		return "/logs/crash.txt", nil
	}
	s.applyEvent(event.Envelope{Topic: event.TopicLaunchExit, Payload: event.LaunchExit{
		Instance: "survival", Code: 1, Err: "oom", At: 1700000000,
		Cause: string(analysis.CauseOutOfMemory), LogPath: "/logs/x.log", CrashReportPath: "/logs/crash-report.txt",
	}})
	if s.confirm == nil || len(s.confirm.Actions) < 2 {
		t.Fatalf("崩溃弹窗缺少快捷操作: %+v", s.confirm)
	}
	dialog := s.confirm
	dialog.Actions[0].OnClick()
	waitUI(t, s, func() bool { return dialog.Note == s.tr(i18n.NoticeCopied) })
	dialog.Actions[1].OnClick()
	waitUI(t, s, func() bool { return strings.Contains(dialog.Note, "/logs/crash.txt") })
	if copied.Instance != "survival" || copied.CrashReportPath != "/logs/crash-report.txt" {
		t.Fatalf("复制请求 = %+v", copied)
	}
	if exported.Instance != "survival" || exported.LogPath != "/logs/x.log" {
		t.Fatalf("导出请求 = %+v", exported)
	}
	// 用户取消会话不应再被当作崩溃。
	s.confirmCancel()
	s.Crashes = nil
	s.applyEvent(event.Envelope{Topic: event.TopicLaunchExit, Payload: event.LaunchExit{
		Instance: "survival", Code: 143, Err: "exit code 143", At: 1700000001, Cancelled: true,
	}})
	if len(s.Crashes) != 0 || s.confirm != nil {
		t.Fatalf("取消会话不应产生崩溃记录或弹窗: crashes=%+v confirm=%+v", s.Crashes, s.confirm)
	}
}

func TestEnsureCrashesLoadsOnceAndMergesEvents(t *testing.T) {
	s := testState(PageCrash)
	calls := 0
	s.Commands.ListCrashes = func(ctx context.Context) ([]CrashView, error) {
		calls++
		return []CrashView{
			{At: 1, Instance: "old", Reason: "legacy"},
			{At: 2, Instance: "live", Reason: "boom"},
		}, nil
	}
	// 崩溃事件先到达：与磁盘记录重复的那条应去重。
	s.Crashes = []CrashView{{At: 2, Instance: "live", Reason: "boom"}}
	s.ensureCrashes()
	s.ensureCrashes()
	waitUI(t, s, func() bool { return s.crashesLoaded })
	s.ensureCrashes()
	if calls != 1 {
		t.Fatalf("ListCrashes calls = %d, want 1", calls)
	}
	if len(s.Crashes) != 2 || s.Crashes[0].Instance != "old" || s.Crashes[1].Instance != "live" {
		t.Fatalf("Crashes = %+v", s.Crashes)
	}
}
