package ui

import (
	"context"
	"errors"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// asyncResult 是后台命令回到 UI 帧的结果。
type asyncResult struct {
	err   error
	after func(error)
}

// spawn 在后台运行命令，并把结果投递回 UI 帧；after 在 UI 线程执行。
func (s *State) spawn(run func(context.Context) error, after func(error)) bool {
	if run == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		if after != nil {
			after(errActionUnavailable)
		}
		return false
	}
	s.LastError = ""
	if s.results == nil {
		s.results = make(chan asyncResult, 64)
	}
	go func() {
		err := run(context.Background())
		s.results <- asyncResult{err: err, after: after}
	}()
	return true
}

// finishAsync 在 UI 线程处理异步结果：错误写 LastError，成功清空，再执行 after。
func (s *State) finishAsync(res asyncResult) {
	switch {
	case errors.Is(res.err, errActionUnavailable):
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
	case res.err != nil:
		s.LastError = res.err.Error()
	default:
		s.LastError = ""
	}
	if res.after != nil {
		res.after(res.err)
	}
}

// refreshLiveState 每帧刷新只读实时状态（任务快照、首次账号加载）。
func (s *State) refreshLiveState() {
	if s.Commands.ListSessions != nil {
		s.Sessions = s.Commands.ListSessions()
	}
	s.applyLauncherVisibility()
	if s.win != nil {
		wantResizable := !s.Settings.LockWindowSize
		if s.win.IsResizable() != wantResizable {
			s.win.SetResizable(wantResizable)
		}
	}
	if s.Settings.MaxLogLines != s.LogMaxLines {
		s.LogMaxLines = s.Settings.MaxLogLines
	}
	if s.logs != nil && s.logs.Limit() != s.LogMaxLines {
		s.logs.Resize(s.LogMaxLines)
	}
	if s.logMaxSeen != s.LogMaxLines {
		s.LogMaxDraft = float64(s.LogMaxLines)
		s.logMaxSeen = s.LogMaxLines
	}
	if s.Commands.SnapshotTasks != nil {
		s.Tasks = s.Commands.SnapshotTasks()
		s.syncJavaTaskChanges()
	}
	if s.Commands.InstancesDirty != nil && s.Commands.InstancesDirty() && s.Commands.RefreshInstances != nil {
		if err := s.Commands.RefreshInstances(context.Background()); err != nil && s.LastError == "" {
			s.LastError = err.Error()
		}
	}
	if !s.announcementLoaded && !s.announcementLoading && s.Commands.FetchAnnouncement != nil {
		s.loadAnnouncement(false)
	}
	if !s.accountsLoaded && !s.accountsLoading && s.Commands.ListAccounts != nil {
		s.loadAccounts()
	}
}
