package ui

import (
	"context"
	"fmt"
	"sort"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// ensureCrashes 首次需要时异步加载持久化的崩溃摘要。
func (s *State) ensureCrashes() {
	if s.crashesLoaded || s.crashesLoading || s.Commands.ListCrashes == nil {
		return
	}
	s.crashesLoading = true
	var list []CrashView
	s.spawn(func(ctx context.Context) error {
		var err error
		list, err = s.Commands.ListCrashes(ctx)
		return err
	}, func(err error) {
		s.crashesLoading = false
		if err != nil {
			return
		}
		s.crashesLoaded = true
		s.Crashes = mergeCrashes(s.Crashes, list)
	})
}

// crashKey 标识一条崩溃摘要，用于合并本次会话收到的事件记录与磁盘加载的记录。
type crashKey struct {
	at       int64
	instance string
	reason   string
}

// mergeCrashes 合并已有崩溃摘要与磁盘加载的摘要：按记录去重，结果按时间升序。
func mergeCrashes(current, loaded []CrashView) []CrashView {
	if len(current) == 0 {
		return loaded
	}
	seen := make(map[crashKey]bool, len(current)+len(loaded))
	out := make([]CrashView, 0, len(current)+len(loaded))
	add := func(crash CrashView) {
		key := crashKey{crash.At, crash.Instance, crash.Reason}
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, crash)
	}
	for _, crash := range loaded {
		add(crash)
	}
	for _, crash := range current {
		add(crash)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}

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
