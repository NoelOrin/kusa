package ui

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func TestConfirmTrashFallsBackToPermanent(t *testing.T) {
	s := testState(PageSaves)
	s.Saves = []SaveView{{ID: "World", Name: "World"}, {ID: "Other", Name: "Other"}}
	var trashCalls, deleteCalls int
	s.Commands.TrashSave = func(ctx context.Context, instance, id string) error {
		trashCalls++
		return platform.ErrUnsupported
	}
	s.Commands.DeleteSave = func(ctx context.Context, instance, id string) error {
		deleteCalls++
		return nil
	}
	s.deleteSave("World")
	if s.confirm == nil || s.confirm.Title != s.tr(i18n.ModalDeleteTitle) {
		t.Fatalf("未弹出删除确认: %+v", s.confirm)
	}
	if s.confirm.Level != NoticeWarning || s.confirm.Danger {
		t.Fatalf("回收站确认分级 = %+v", s.confirm)
	}
	if !s.confirmAccept() {
		t.Fatal("确认按钮未生效")
	}
	if trashCalls != 1 || deleteCalls != 0 {
		t.Fatalf("应只尝试回收站: trash=%d delete=%d", trashCalls, deleteCalls)
	}
	if s.confirm == nil || s.confirm.Title != s.tr(i18n.ModalPermanentTitle) {
		t.Fatalf("回收站不支持时应二次确认永久删除: %+v", s.confirm)
	}
	if s.confirm.Level != NoticeError || !s.confirm.Danger {
		t.Fatalf("永久删除确认分级 = %+v", s.confirm)
	}
	if !s.confirmAccept() {
		t.Fatal("二次确认未生效")
	}
	if deleteCalls != 1 || len(s.Saves) != 1 || s.Saves[0].ID != "Other" {
		t.Fatalf("永久删除后状态: delete=%d saves=%+v", deleteCalls, s.Saves)
	}
}

func TestConfirmTrashSuccessDoesNotDeletePermanently(t *testing.T) {
	s := testState(PageSaves)
	s.Saves = []SaveView{{ID: "World"}}
	var trashCalls, deleteCalls int
	s.Commands.TrashSave = func(ctx context.Context, instance, id string) error {
		trashCalls++
		return nil
	}
	s.Commands.DeleteSave = func(ctx context.Context, instance, id string) error {
		deleteCalls++
		return nil
	}
	s.deleteSave("World")
	if !s.confirmAccept() {
		t.Fatal("确认按钮未生效")
	}
	if trashCalls != 1 || deleteCalls != 0 || s.confirm != nil || len(s.Saves) != 0 {
		t.Fatalf("回收站删除状态: trash=%d delete=%d confirm=%+v saves=%+v", trashCalls, deleteCalls, s.confirm, s.Saves)
	}
}

func TestConfirmCancelDoesNotRunAction(t *testing.T) {
	s := testState(PageSaves)
	s.Saves = []SaveView{{ID: "World"}}
	called := false
	s.Commands.DeleteSave = func(ctx context.Context, instance, id string) error {
		called = true
		return nil
	}
	s.deleteSave("World")
	if !s.confirmCancel() {
		t.Fatal("取消未关闭弹窗")
	}
	if called || len(s.Saves) != 1 || s.confirm != nil {
		t.Fatalf("取消后不应删除: called=%v saves=%+v confirm=%+v", called, s.Saves, s.confirm)
	}
}

func TestConfirmModalRendersAndClicks(t *testing.T) {
	s := testState(PageLaunch)
	var accepted, cancelled bool
	s.askConfirm(ConfirmDialog{
		Title:        "测试弹窗",
		Body:         "弹窗正文",
		ConfirmLabel: "执行",
		CancelLabel:  "算了",
		OnConfirm:    func() { accepted = true },
	})
	tt := ui.NewTester(s.View, 850, 500)
	if !tt.HasText("测试弹窗") || !tt.HasText("弹窗正文") {
		t.Fatalf("弹窗内容未渲染: %v", tt.Texts())
	}
	if err := tt.Click("算了"); err != nil {
		t.Fatalf("点击取消: %v", err)
	}
	tt.Advance(time.Second)
	if accepted || s.confirm != nil {
		t.Fatalf("取消后状态: accepted=%v confirm=%+v", accepted, s.confirm)
	}
	s.askConfirm(ConfirmDialog{
		Title:        "测试弹窗2",
		Body:         "再次确认",
		ConfirmLabel: "执行",
		CancelLabel:  "算了",
		OnConfirm:    func() { accepted = true },
	})
	tt2 := ui.NewTester(s.View, 850, 500)
	if err := tt2.Click("执行"); err != nil {
		t.Fatalf("点击确认: %v", err)
	}
	tt2.Advance(time.Second)
	if !accepted || s.confirm != nil {
		t.Fatalf("确认后状态: accepted=%v confirm=%+v", accepted, s.confirm)
	}
	_ = cancelled
}

func TestTrashErrorShownInLastError(t *testing.T) {
	s := testState(PageSaves)
	s.Saves = []SaveView{{ID: "World"}}
	s.Commands.TrashSave = func(ctx context.Context, instance, id string) error {
		return errors.New("disk busy")
	}
	s.deleteSave("World")
	s.confirmAccept()
	if s.LastError != "disk busy" || len(s.Saves) != 1 || s.confirm != nil {
		t.Fatalf("回收站失败状态: err=%q saves=%+v confirm=%+v", s.LastError, s.Saves, s.confirm)
	}
}

func TestVersionInjectedIntoAboutPage(t *testing.T) {
	s := testState(PageSetupAbout)
	s.Version = "9.9.9"
	tt := ui.NewTester(s.View, 850, 500)
	if !tt.HasText("v9.9.9") {
		t.Fatalf("关于页未显示注入版本: %v", tt.Texts())
	}
	if tt.HasText("v0.1.0") {
		t.Fatalf("关于页不应写死 v0.1.0: %v", tt.Texts())
	}
}
