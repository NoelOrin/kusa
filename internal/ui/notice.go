package ui

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"
)

// NoticeLevel 是用户消息的分级：决定消息的语义色与图标。
//
// 分级同时作用于轻提示（toast）与弹窗（ConfirmDialog）：
//   - NoticeInfo：一般信息与普通确认；
//   - NoticeSuccess：操作成功的反馈；
//   - NoticeWarning：需要注意但未失败的消息；
//   - NoticeError：失败消息与危险操作的确认（弹窗确认按钮可再用 Danger 标成危险色）。
type NoticeLevel int

const (
	// NoticeInfo 是一般信息与普通确认。
	NoticeInfo NoticeLevel = iota
	// NoticeSuccess 是操作成功的反馈。
	NoticeSuccess
	// NoticeWarning 是需要注意但未失败的消息。
	NoticeWarning
	// NoticeError 是失败消息与危险操作的确认。
	NoticeError
)

// tone 返回级别对应的语义色与图标。
func (l NoticeLevel) tone(tk *lobetheme.Tokens) (ui.Color, func() *ui.SVG) {
	switch l {
	case NoticeSuccess:
		return tk.Success, lucide.CircleCheck
	case NoticeWarning:
		return tk.Warning, lucide.TriangleAlert
	case NoticeError:
		return tk.Error, lucide.CircleX
	default:
		return tk.Info, lucide.Info
	}
}

// toastType 返回级别对应的 toast 类型。
func (l NoticeLevel) toastType() feedback.ToastType {
	switch l {
	case NoticeSuccess:
		return feedback.ToastSuccess
	case NoticeWarning:
		return feedback.ToastWarning
	case NoticeError:
		return feedback.ToastError
	default:
		return feedback.ToastInfo
	}
}

// timeout 返回级别对应的默认展示时长：越重要停留越久。
func (l NoticeLevel) timeout() time.Duration {
	switch l {
	case NoticeWarning:
		return 6 * time.Second
	case NoticeError:
		return 8 * time.Second
	default:
		return 5 * time.Second
	}
}

// Toast 是一条待展示的分级轻提示。
type Toast struct {
	// Level 是消息级别。
	Level NoticeLevel
	// Title 是主文案。
	Title string
	// Description 是补充说明，可为空。
	Description string
}

// toast 记一条分级轻提示；View 在下一帧把它交给 ToastHost 展示后清空。
func (s *State) toast(level NoticeLevel, title, description string) {
	s.toasts = append(s.toasts, Toast{Level: level, Title: title, Description: description})
}

// flushToasts 把积攒的轻提示交给 ToastHost。
func (s *State) flushToasts(c *ui.Context) {
	for _, t := range s.toasts {
		feedback.ShowToast(c, feedback.ToastProps{
			Title: t.Title, Description: t.Description,
			Type: t.Level.toastType(), Timeout: t.Level.timeout(),
		})
	}
	s.toasts = nil
}

// noticeBody 绘制弹窗正文：级别图标 + 正文文字。
func noticeBody(c *ui.Context, level NoticeLevel, body string) {
	tk := lobetheme.TokensOf(c)
	accent, glyph := level.tone(tk)
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
		ui.Row(c).Height(21).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, glyph()).FontSize(18).TextColor(accent)
		})
		ui.Column(c).Grow(1).Basis(0).Children(func() {
			ui.Text(c, body).FontSize(12.5).LineHeight(1.7).TextColor(tk.TextSecondary)
		})
	})
}
