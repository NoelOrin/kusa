package ui

import (
	"context"
	"errors"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// checkUpdate 手动检查更新并记录检查中/无更新/可用更新/错误状态。
func (s *State) checkUpdate() {
	if s.UpdateChecking || s.UpdateApply.Active {
		return
	}
	s.UpdateChecking = true
	s.UpdateCheckErr = ""
	var result UpdateView
	s.spawn(func(ctx context.Context) error {
		if s.Commands.CheckUpdate == nil {
			return errActionUnavailable
		}
		var err error
		result, err = s.Commands.CheckUpdate(ctx, s.SettingsDraft.UpdateChannel)
		return err
	}, func(err error) {
		s.UpdateChecking = false
		if err != nil {
			if errors.Is(err, errActionUnavailable) {
				s.UpdateCheckErr = s.tr(i18n.ErrorActionUnavailable)
			} else {
				s.UpdateCheckErr = err.Error()
			}
			return
		}
		s.UpdateCheckErr = ""
		s.UpdateChecked = true
		if !s.UpdateApply.Ready || s.Update.Version != result.Version {
			s.UpdateApply = UpdateApplyView{}
		}
		s.Update = result
	})
}

// applyUpdate 下载、校验并安装可用更新，完成后提示手动重启。
func (s *State) applyUpdate() {
	if s.UpdateApply.Active || s.UpdateApply.Ready || s.UpdateChecking || !s.Update.Available {
		return
	}
	s.UpdateApply = UpdateApplyView{Active: true, Stage: event.UpdateStageDownloading}
	s.spawn(func(ctx context.Context) error {
		if s.Commands.ApplyUpdate == nil {
			return errActionUnavailable
		}
		return s.Commands.ApplyUpdate(ctx)
	}, func(err error) {
		s.UpdateApply.Active = false
		s.UpdateApply.Stage = ""
		s.UpdateApply.Done, s.UpdateApply.Total, s.UpdateApply.SpeedBPS = 0, 0, 0
		if err != nil {
			if errors.Is(err, errActionUnavailable) {
				s.UpdateApply.Err = s.tr(i18n.ErrorActionUnavailable)
			} else {
				s.UpdateApply.Err = err.Error()
			}
			return
		}
		s.UpdateApply.Ready = true
		s.UpdateApply.Err = ""
	})
}
