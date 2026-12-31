package ui

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func TestLogLevelFilterCombinesWithKeyword(t *testing.T) {
	s := testState(PageLogs)
	s.logs.Clear()
	s.RecentLog = nil
	s.LogFilter = ""
	s.LogLevels = map[string]bool{}
	s.logs.Push(LogLine{Seq: 1, Instance: "a", Line: "hello info", Level: "INFO"})
	s.logs.Push(LogLine{Seq: 2, Instance: "a", Line: "hello error", Level: "ERROR"})
	s.logs.Push(LogLine{Seq: 3, Instance: "a", Line: "boom error", Level: "ERROR"})
	s.logs.Push(LogLine{Seq: 4, Instance: "a", Line: "no level"})
	if got := s.filteredLogs(); len(got) != 4 {
		t.Fatalf("未过滤应返回全部 4 行，得到 %d", len(got))
	}
	s.toggleLogLevel("ERROR")
	if got := s.filteredLogs(); len(got) != 2 || got[0].Seq != 2 || got[1].Seq != 3 {
		t.Fatalf("仅 ERROR 过滤结果 = %+v", got)
	}
	s.LogFilter = "hello"
	if got := s.filteredLogs(); len(got) != 1 || got[0].Seq != 2 {
		t.Fatalf("ERROR+关键词过滤结果 = %+v", got)
	}
	s.toggleLogLevel("")
	if got := s.filteredLogs(); len(got) != 2 || got[0].Seq != 1 || got[1].Seq != 2 {
		t.Fatalf("清空级别过滤后应保留关键词过滤，得到 %+v", got)
	}
	s.LogFilter = ""
	s.toggleLogLevel("INFO")
	if got := s.filteredLogs(); len(got) != 2 || got[0].Seq != 1 || got[1].Seq != 4 {
		t.Fatalf("INFO 过滤应包含无级别行，得到 %+v", got)
	}
}

func TestLogMaxLinesApplySavesSettingsAndResizesRing(t *testing.T) {
	s := testState(PageLogs)
	s.Settings.MaxLogLines = 1000
	s.LogMaxLines = 1000
	s.LogMaxDraft = 5
	s.SettingsDraft.LogDebug = true
	s.SettingsDraft.LogRetainDays = 14
	s.SettingsDraft.LogMaxSizeMB = 128
	s.logs.Resize(1000)
	for i := 1; i <= 10; i++ {
		s.logs.Push(LogLine{Seq: uint64(i), Line: "x"})
	}
	var saved SettingsView
	s.Commands.SaveSettings = func(ctx context.Context, v SettingsView) error {
		saved = v
		return nil
	}
	s.applyLogSettings()
	waitUI(t, s, func() bool { return saved.MaxLogLines == 5 })
	if !saved.LogDebug || saved.LogRetainDays != 14 || saved.LogMaxSizeMB != 128 {
		t.Fatalf("日志保留设置未保存: %+v", saved)
	}
	if s.LogMaxLines != 5 || s.logs.Limit() != 5 || s.logs.Len() != 5 {
		t.Fatalf("应用最大行数后状态 = max=%d limit=%d len=%d", s.LogMaxLines, s.logs.Limit(), s.logs.Len())
	}
	if s.settingsSeen.MaxLogLines == 5 {
		t.Fatal("设置草稿不应被日志页直接标记为已同步")
	}
}

func TestSessionsCardActions(t *testing.T) {
	s := testState(PageLogs)
	s.Sessions = []SessionView{{Instance: "survival", PID: 4242, State: "running"}}
	var canceled, killed, exported string
	s.Commands.CancelLaunch = func(ctx context.Context, instance string) error {
		canceled = instance
		return nil
	}
	s.Commands.KillLaunch = func(ctx context.Context, instance string) error {
		killed = instance
		return nil
	}
	s.Commands.SelectSavePath = func(ctx context.Context, defaultName string) (string, error) {
		if defaultName != "survival-stack.txt" {
			t.Errorf("默认运行栈文件名 = %q", defaultName)
		}
		return "/tmp/stack.txt", nil
	}
	s.Commands.ExportStack = func(ctx context.Context, instance, dest string) error {
		exported = instance + ":" + dest
		return nil
	}
	tt := ui.NewTester(s.View, 1000, 900)
	if !tt.HasText(s.tr(i18n.SessionsTitle)) || !tt.HasText("PID 4242") {
		t.Fatalf("会话卡未渲染: %v", tt.Texts())
	}
	if err := tt.Click(s.tr(i18n.ActionEndProcess)); err != nil {
		t.Fatalf("点击结束进程: %v", err)
	}
	waitUI(t, s, func() bool { return canceled == "survival" })
	if err := tt.Click(s.tr(i18n.ActionForceEnd)); err != nil {
		t.Fatalf("点击强制结束: %v", err)
	}
	waitUI(t, s, func() bool { return killed == "survival" })
	if err := tt.Click(s.tr(i18n.ActionExportStack)); err != nil {
		t.Fatalf("点击导出运行栈: %v", err)
	}
	waitUI(t, s, func() bool { return exported == "survival:/tmp/stack.txt" })
}
