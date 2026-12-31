package ui

import (
	"context"
	"errors"
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// DialogAction 是弹窗正文中的次级快捷操作。
type DialogAction struct {
	// Label 是按钮文案。
	Label string
	// OnClick 在用户点击按钮时调用。
	OnClick func()
}

// ConfirmDialog 是一个窗内确认弹窗的只读快照与确认动作。
type ConfirmDialog struct {
	// Title 是弹窗标题。
	Title string
	// Body 是弹窗正文。
	Body string
	// ConfirmLabel 是主按钮文案。
	ConfirmLabel string
	// CancelLabel 是取消按钮文案；空时使用通用取消文案。
	CancelLabel string
	// Level 是消息分级：决定正文图标的语义色。
	Level NoticeLevel
	// Danger 表示确认动作具破坏性（不可逆删除等）：主按钮使用错误色。
	Danger bool
	// Note 是正文下方的状态提示（如“已复制”“已导出到 …”）。
	Note string
	// Actions 是正文内的次级快捷操作按钮。
	Actions []DialogAction
	// OnConfirm 在用户确认后、弹窗关闭后调用。
	OnConfirm func()
}

// askConfirm 打开一个确认弹窗。
func (s *State) askConfirm(d ConfirmDialog) *ConfirmDialog {
	if d.CancelLabel == "" {
		d.CancelLabel = s.tr(i18n.ActionCancel)
	}
	if d.ConfirmLabel == "" {
		d.ConfirmLabel = s.tr(i18n.ModalConfirm)
	}
	s.confirm = &d
	s.confirmOpen = true
	return s.confirm
}

// confirmAccept 模拟用户点击确认按钮；供测试与键盘快捷键复用。
func (s *State) confirmAccept() bool {
	if s.confirm == nil || !s.confirmOpen {
		return false
	}
	d := s.confirm
	s.confirm = nil
	s.confirmOpen = false
	if d.OnConfirm != nil {
		d.OnConfirm()
	}
	return true
}

// confirmCancel 关闭确认弹窗而不执行动作。
func (s *State) confirmCancel() bool {
	if s.confirm == nil || !s.confirmOpen {
		return false
	}
	s.confirm = nil
	s.confirmOpen = false
	return true
}

// viewConfirm 在当前帧渲染确认弹窗；Esc、点遮罩或取消按钮只关闭弹窗。
func (s *State) viewConfirm(c *ui.Context) {
	if s.confirm == nil {
		return
	}
	d := s.confirm
	if !s.confirmOpen {
		s.confirm = nil
		return
	}
	tk := lobetheme.TokensOf(c)
	confirmed := false
	ok := feedback.Modal(c, &s.confirmOpen, feedback.ModalProps{
		Title:      d.Title,
		OkText:     d.ConfirmLabel,
		CancelText: d.CancelLabel,
		Width:      420,
		NoFooter:   d.Danger,
	}, func() {
		noticeBody(c, d.Level, d.Body)
		if d.Note != "" {
			ui.Text(c, d.Note).FontSize(11.5).TextColor(tk.Primary).LineHeight(1.7)
		}
		if len(d.Actions) > 0 {
			ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
				for _, act := range d.Actions {
					action := act
					btn := uiButtonSecondary(c, action.Label)
					if btn.Clicked() && action.OnClick != nil {
						action.OnClick()
					}
				}
			})
		}
		if d.Danger {
			ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Margin(12, 0, 0, 0).Children(func() {
				if action.Button(c, d.CancelLabel, action.ButtonProps{}).Clicked() {
					s.confirmOpen = false
				}
				if uiDangerButton(c, d.ConfirmLabel).Clicked() {
					confirmed = true
				}
			})
		}
	})
	if confirmed {
		ok = true
	}
	switch {
	case ok:
		s.confirm = nil
		s.confirmOpen = false
		if d.OnConfirm != nil {
			d.OnConfirm()
		}
	case !s.confirmOpen:
		s.confirm = nil
	}
}

// confirmTrash 删除前确认：优先移到回收站；平台不支持（或未注入回收站命令）时
// 再弹出二次确认，确认后才永久删除。subject 用于正文中的对象名称。
func (s *State) confirmTrash(subject string, trash, permanent func(context.Context) error, onSuccess func()) {
	permanentConfirm := func() {
		s.askConfirm(ConfirmDialog{
			Title:        s.tr(i18n.ModalPermanentTitle),
			Body:         fmt.Sprintf(s.tr(i18n.ModalPermanentBody), subject),
			ConfirmLabel: s.tr(i18n.ModalPermanentDelete),
			Level:        NoticeError,
			Danger:       true,
			OnConfirm: func() {
				if permanent == nil {
					s.LastError = s.tr(i18n.ErrorActionUnavailable)
					return
				}
				if err := permanent(context.Background()); err != nil {
					s.LastError = err.Error()
					return
				}
				s.LastError = ""
				if onSuccess != nil {
					onSuccess()
				}
			},
		})
	}
	if trash == nil {
		permanentConfirm()
		return
	}
	s.askConfirm(ConfirmDialog{
		Title:        s.tr(i18n.ModalDeleteTitle),
		Body:         fmt.Sprintf(s.tr(i18n.ModalTrashBody), subject),
		ConfirmLabel: s.tr(i18n.ModalTrash),
		Level:        NoticeWarning,
		OnConfirm: func() {
			err := trash(context.Background())
			if err == nil {
				s.LastError = ""
				if onSuccess != nil {
					onSuccess()
				}
				return
			}
			if errors.Is(err, platform.ErrUnsupported) {
				permanentConfirm()
				return
			}
			s.LastError = err.Error()
		},
	})
}
