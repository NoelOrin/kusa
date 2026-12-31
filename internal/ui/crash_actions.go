package ui

import (
	"context"
	"fmt"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// crashRequestFromView 把崩溃快照转为复制/导出命令所需的请求。
func crashRequestFromView(crash CrashView) CrashReportRequest {
	return CrashReportRequest{
		Instance: crash.Instance, Reason: crash.Reason, At: crash.At,
		Cause: crash.Cause, Evidence: append([]string(nil), crash.Evidence...),
		LogPath: crash.LogPath, CrashReportPath: crash.CrashReportPath,
	}
}

// setDialogNote 在弹窗仍打开时更新其状态提示。
func (s *State) setDialogNote(dialog *ConfirmDialog, note string) {
	if dialog == nil || s.confirm != dialog {
		return
	}
	dialog.Note = note
}

// copyCrash 把完整崩溃日志写入剪贴板；dialog 非空时在弹窗内显示结果提示。
func (s *State) copyCrash(req CrashReportRequest, dialog *ConfirmDialog) {
	if s.Commands.CopyCrashReport == nil {
		s.setDialogNote(dialog, s.tr(i18n.ErrorActionUnavailable))
		return
	}
	s.spawn(func(ctx context.Context) error {
		return s.Commands.CopyCrashReport(ctx, req)
	}, func(err error) {
		if err != nil {
			s.setDialogNote(dialog, err.Error())
			return
		}
		s.setDialogNote(dialog, s.tr(i18n.NoticeCopied))
	})
}

// exportCrashQuick 把完整崩溃日志导出为 logs/ 下的单个文本文件。
// dialog 非空时在弹窗内显示导出路径；否则弹出导出结果确认框。
func (s *State) exportCrashQuick(req CrashReportRequest, dialog *ConfirmDialog) {
	if s.Commands.ExportCrashReport == nil {
		s.setDialogNote(dialog, s.tr(i18n.ErrorActionUnavailable))
		return
	}
	var dest string
	s.spawn(func(ctx context.Context) error {
		path, err := s.Commands.ExportCrashReport(ctx, req)
		if err == nil {
			dest = path
		}
		return err
	}, func(err error) {
		if err != nil {
			s.setDialogNote(dialog, err.Error())
			return
		}
		if dialog != nil {
			s.setDialogNote(dialog, fmt.Sprintf(s.tr(i18n.CrashExported), dest))
			return
		}
		s.askConfirm(ConfirmDialog{
			Title:        s.tr(i18n.CrashExportDoneTitle),
			Body:         fmt.Sprintf(s.tr(i18n.CrashExported), dest),
			ConfirmLabel: s.tr(i18n.ActionReveal),
			CancelLabel:  s.tr(i18n.ActionClose),
			Level:        NoticeSuccess,
			OnConfirm:    func() { s.reveal(dest) },
		})
	})
}
