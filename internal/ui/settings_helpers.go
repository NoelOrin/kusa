package ui

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// triStateSelect 绘制「继承 / 开 / 关」三态选择。
func (s *State) triStateSelect(c *ui.Context, label i18n.Key, value *string) {
	s.formField(c, label, func() {
		field.Select(c, value, field.SelectProps{Variant: field.InputFilled,
			Options: []field.SelectOption{
				{Value: FullscreenInherit, Label: s.tr(i18n.InstanceFullscreenInherit)},
				{Value: FullscreenOn, Label: s.tr(i18n.InstanceFullscreenOn)},
				{Value: FullscreenOff, Label: s.tr(i18n.InstanceFullscreenOff)},
			},
		})
	})
}

// formatDateTime 按区域设置格式化日期时间。
func (s *State) formatDateTime(t time.Time) string {
	if strings.HasPrefix(strings.ToLower(s.Region), "en") {
		return t.Format("Jan 2, 2006 15:04:05")
	}
	return t.Format("2006-01-02 15:04:05")
}

// formatShortDateTime 按区域设置格式化短日期时间。
func (s *State) formatShortDateTime(t time.Time) string {
	if strings.HasPrefix(strings.ToLower(s.Region), "en") {
		return t.Format("Jan 2, 2006 15:04")
	}
	return t.Format("2006-01-02 15:04")
}

// modTitleAndMeta 根据模组显示样式返回标题与副标题。
func (s *State) modTitleAndMeta(mod ModView) (string, string) {
	if s.Settings.ModManageStyle == "filename" {
		return mod.FileName, mod.Name + " · " + mod.Version
	}
	return mod.Name, mod.FileName + " · " + mod.Version
}
