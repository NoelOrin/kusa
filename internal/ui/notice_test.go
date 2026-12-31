package ui

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func TestNoticeLevelsMapToToneTypeAndTimeout(t *testing.T) {
	tk := lobetheme.Light()
	cases := []struct {
		level   NoticeLevel
		color   ui.Color
		typ     feedback.ToastType
		timeout time.Duration
	}{
		{NoticeInfo, tk.Info, feedback.ToastInfo, 5 * time.Second},
		{NoticeSuccess, tk.Success, feedback.ToastSuccess, 5 * time.Second},
		{NoticeWarning, tk.Warning, feedback.ToastWarning, 6 * time.Second},
		{NoticeError, tk.Error, feedback.ToastError, 8 * time.Second},
	}
	for _, tc := range cases {
		color, glyph := tc.level.tone(tk)
		if color != tc.color || glyph == nil {
			t.Errorf("level %d tone = %v, hasGlyph=%v, want %v", tc.level, color, glyph != nil, tc.color)
		}
		if got := tc.level.toastType(); got != tc.typ {
			t.Errorf("level %d toast type = %v, want %v", tc.level, got, tc.typ)
		}
		if got := tc.level.timeout(); got != tc.timeout {
			t.Errorf("level %d timeout = %v, want %v", tc.level, got, tc.timeout)
		}
	}
}

func TestToastShownByHostThenExpires(t *testing.T) {
	s := testState(PageLaunch)
	tt := ui.NewTester(s.View, 850, 500)
	s.toast(NoticeSuccess, "已复制到剪贴板", "补充说明")
	tt.Frame()
	if !tt.HasText("已复制到剪贴板") || !tt.HasText("补充说明") {
		t.Fatalf("toast 未在 ToastHost 中显示: %v", tt.Texts())
	}
	if len(s.toasts) != 0 {
		t.Fatalf("toast 交接后队列应清空: %+v", s.toasts)
	}
	tt.Advance(6 * time.Second)
	if tt.HasText("已复制到剪贴板") {
		t.Fatalf("成功 toast 到期后仍在: %v", tt.Texts())
	}
}

func TestWarningToastStaysLongerThanSuccess(t *testing.T) {
	s := testState(PageLaunch)
	tt := ui.NewTester(s.View, 850, 500)
	s.toast(NoticeWarning, "降级提示", "")
	tt.Frame()
	if !tt.HasText("降级提示") {
		t.Fatalf("警告 toast 未显示: %v", tt.Texts())
	}
	tt.Advance(5*time.Second + 500*time.Millisecond)
	if !tt.HasText("降级提示") {
		t.Fatalf("警告 toast 不应在 5 秒时消失: %v", tt.Texts())
	}
	tt.Advance(2 * time.Second)
	if tt.HasText("降级提示") {
		t.Fatalf("警告 toast 到期后仍在: %v", tt.Texts())
	}
}

func TestCopyTextShowsSuccessToast(t *testing.T) {
	s := testState(PageHelp)
	s.Commands.CopyText = func(context.Context, string) error { return nil }
	tt := ui.NewTester(s.View, 850, 500)
	s.copyText("https://example.com")
	tt.Frame()
	if !tt.HasText(s.tr(i18n.NoticeCopied)) {
		t.Fatalf("复制成功未弹 toast: %v", tt.Texts())
	}
	if s.LastError != "" {
		t.Fatalf("复制成功不应写 LastError: %q", s.LastError)
	}
}

func TestSaveSettingsShowsSuccessToast(t *testing.T) {
	s := testState(PageSetupMisc)
	saved := false
	s.Commands.SaveSettings = func(context.Context, SettingsView) error { saved = true; return nil }
	tt := ui.NewTester(s.View, 850, 500)
	s.saveSettings()
	tt.Frame()
	if !saved || !tt.HasText(s.tr(i18n.NoticeSettingsSaved)) {
		t.Fatalf("保存设置后未弹成功 toast: saved=%v texts=%v", saved, tt.Texts())
	}
}

func TestExportSettingsShowsSuccessToast(t *testing.T) {
	s := testState(PageSetupMisc)
	s.Commands.SelectSavePath = func(context.Context, string) (string, error) { return "/tmp/kusa-settings.json", nil }
	exported := false
	s.Commands.ExportSettings = func(context.Context, string) error { exported = true; return nil }
	s.exportSettings()
	if !exported || len(s.toasts) != 1 || s.toasts[0].Level != NoticeSuccess || s.toasts[0].Title != s.tr(i18n.SettingsExportConfigSuccess) {
		t.Fatalf("导出设置 toast = %+v exported=%v", s.toasts, exported)
	}
}

func TestImportSettingsConfirmLevelAndSuccessToast(t *testing.T) {
	s := testState(PageSetupMisc)
	s.Commands.SelectFile = func(context.Context) (string, error) { return "/tmp/kusa-settings.json", nil }
	imported := false
	s.Commands.ImportSettings = func(context.Context, string) error { imported = true; return nil }
	s.importSettings()
	if s.confirm == nil || s.confirm.Level != NoticeWarning || s.confirm.Danger {
		t.Fatalf("导入确认弹窗分级 = %+v", s.confirm)
	}
	if !s.confirmAccept() {
		t.Fatal("确认导入未生效")
	}
	waitUI(t, s, func() bool { return imported && len(s.toasts) == 1 })
	if s.toasts[0].Level != NoticeSuccess || s.toasts[0].Title != s.tr(i18n.SettingsImportConfigSuccess) {
		t.Fatalf("导入成功 toast = %+v", s.toasts)
	}
}

func TestDangerConfirmDialogRendersAndAccepts(t *testing.T) {
	s := testState(PageSaves)
	accepted := false
	s.askConfirm(ConfirmDialog{
		Title:        "删除存档",
		Body:         "确认永久删除？",
		ConfirmLabel: "永久删除",
		CancelLabel:  "取消",
		Level:        NoticeError,
		Danger:       true,
		OnConfirm:    func() { accepted = true },
	})
	tt := ui.NewTester(s.View, 850, 500)
	if !tt.HasText("删除存档") || !tt.HasText("确认永久删除？") {
		t.Fatalf("危险确认弹窗未渲染: %v", tt.Texts())
	}
	if err := tt.Click("永久删除"); err != nil {
		t.Fatalf("点击危险确认按钮: %v", err)
	}
	tt.Advance(time.Second)
	if !accepted || s.confirm != nil {
		t.Fatalf("确认后状态: accepted=%v confirm=%+v", accepted, s.confirm)
	}
}

func TestDangerConfirmDialogCancelDoesNotAccept(t *testing.T) {
	s := testState(PageSaves)
	accepted := false
	s.askConfirm(ConfirmDialog{
		Title:        "删除存档",
		Body:         "确认永久删除？",
		ConfirmLabel: "永久删除",
		CancelLabel:  "取消",
		Level:        NoticeError,
		Danger:       true,
		OnConfirm:    func() { accepted = true },
	})
	tt := ui.NewTester(s.View, 850, 500)
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击取消按钮: %v", err)
	}
	tt.Advance(time.Second)
	if accepted || s.confirm != nil {
		t.Fatalf("取消后状态: accepted=%v confirm=%+v", accepted, s.confirm)
	}
}
