package ui

import (
	"fmt"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

const (
	// eventBuffer 是 UI 事件通道容量；写满后丢弃新事件，绝不阻塞发布方。
	eventBuffer = 256
	// recentLogLimit 是启动页与首页保留的最近日志行数。
	recentLogLimit = 50
)

// Subscribe 订阅 7 个固定 topic，并返回幂等的退订函数。
//
// handler 只做非阻塞写 channel；快照字段全部在 UI 帧的 drainEvents 里更新。
func (s *State) Subscribe(bus *event.Bus) func() {
	if bus == nil {
		return func() {}
	}
	topics := []string{
		event.TopicDownloadProgress,
		event.TopicInstallProgress,
		event.TopicLaunchOutput,
		event.TopicLaunchExit,
		event.TopicLaunchStage,
		event.TopicConfigChanged,
		event.TopicUpdateAvailable,
		event.TopicUpdateProgress,
		event.TopicAccountDeviceCode,
	}
	unsubs := make([]func(), 0, len(topics))
	for _, topic := range topics {
		unsubs = append(unsubs, bus.Subscribe(topic, func(payload any) {
			select {
			case s.events <- event.Envelope{Topic: topic, Payload: payload}:
			default:
				s.eventDrops.Add(1)
			}
		}))
	}
	return func() {
		for _, unsub := range unsubs {
			unsub()
		}
	}
}

// DroppedEvents 返回因事件队列写满而丢弃的事件数。
func (s *State) DroppedEvents() uint64 {
	if s == nil {
		return 0
	}
	return s.eventDrops.Load()
}

// drainEvents 在 UI 线程消费当前积压的事件并更新只读快照。
func (s *State) drainEvents() {
	for {
		if s.drops != nil {
			select {
			case paths := <-s.drops:
				s.handleDroppedFiles(paths)
				continue
			default:
			}
		}
		if s.events != nil {
			select {
			case env := <-s.events:
				s.applyEvent(env)
				continue
			default:
			}
		}
		if s.results != nil {
			select {
			case res := <-s.results:
				s.finishAsync(res)
				continue
			default:
			}
		}
		return
	}
}

// applyEvent 把单个事件并入对应快照。
func (s *State) applyEvent(env event.Envelope) {
	switch env.Topic {
	case event.TopicDownloadProgress:
		p, ok := env.Payload.(event.DownloadProgress)
		if !ok {
			return
		}
		s.Downloads.Merge(ProgressView{
			Name: p.Name, Step: p.Source, Done: p.Done, Total: p.Total, SpeedBPS: p.SpeedBPS,
		})
	case event.TopicInstallProgress:
		p, ok := env.Payload.(event.InstallProgress)
		if !ok {
			return
		}
		s.Installs.Merge(ProgressView{
			Name: p.VersionID, Step: p.Step, Done: int64(p.Done), Total: int64(p.Total),
		})
	case event.TopicLaunchOutput:
		p, ok := env.Payload.(event.LaunchOutput)
		if !ok {
			return
		}
		s.pushLog(LogLine{Seq: p.Seq, Instance: p.Instance, Line: p.Line, Level: p.Level})
		s.setRunning(p.Instance, true)
	case event.TopicLaunchStage:
		p, ok := env.Payload.(event.LaunchStage)
		if !ok {
			return
		}
		if s.LaunchStages == nil {
			s.LaunchStages = map[string]string{}
		}
		s.LaunchStages[p.Instance] = p.Stage
	case event.TopicLaunchExit:
		p, ok := env.Payload.(event.LaunchExit)
		if !ok {
			return
		}
		delete(s.LaunchStages, p.Instance)
		s.setRunning(p.Instance, false)
		if p.Cancelled {
			return
		}
		if p.Err != "" || p.Code != 0 {
			reason := p.Err
			if reason == "" {
				reason = fmt.Sprintf("%s %d", s.tr(i18n.CrashExitCode), p.Code)
			}
			crash := CrashView{
				At: p.At, Instance: p.Instance, Reason: reason,
				Cause: p.Cause, Evidence: append([]string(nil), p.Evidence...),
				LogPath: p.LogPath, CrashReportPath: p.CrashReportPath,
			}
			s.Crashes = append(s.Crashes, crash)
			if s.Settings.DisableCrashAnalysis {
				return
			}
			body := fmt.Sprintf(s.tr(i18n.CrashDialogBodyUnknown), reason)
			if titleKey, ok := crashCauseTitleKey(p.Cause); ok {
				body = fmt.Sprintf(s.tr(i18n.CrashDialogBody), s.tr(titleKey), reason)
			}
			req := crashRequestFromView(crash)
			var dialog *ConfirmDialog
			actions := []DialogAction{
				{Label: s.tr(i18n.ActionCopyCrash), OnClick: func() { s.copyCrash(req, dialog) }},
				{Label: s.tr(i18n.ActionExportCrash), OnClick: func() { s.exportCrashQuick(req, dialog) }},
			}
			if p.LogPath != "" {
				actions = append(actions, DialogAction{
					Label:   s.tr(i18n.ActionReveal),
					OnClick: func() { s.reveal(p.LogPath) },
				})
			}
			dialog = s.askConfirm(ConfirmDialog{
				Title:        s.tr(i18n.CrashDialogTitle),
				Body:         body,
				ConfirmLabel: s.tr(i18n.CrashDialogAction),
				CancelLabel:  s.tr(i18n.ActionClose),
				Level:        NoticeError,
				Actions:      actions,
				OnConfirm:    func() { s.Select(PageCrash) },
			})
		}
	case event.TopicConfigChanged:
		p, ok := env.Payload.(event.ConfigChanged)
		if !ok {
			return
		}
		s.applyConfigChanged(p)
	case event.TopicUpdateAvailable:
		p, ok := env.Payload.(event.UpdateAvailable)
		if !ok {
			return
		}
		if !s.UpdateApply.Active && (!s.UpdateApply.Ready || s.Update.Version != p.Version) {
			s.UpdateApply = UpdateApplyView{}
		}
		s.Update = UpdateView{
			Available: true, Version: p.Version, URL: p.URL, Notes: p.Notes, PublishedAt: p.PublishedAt,
		}
	case event.TopicAccountDeviceCode:
		p, ok := env.Payload.(event.AccountDeviceCode)
		if !ok {
			return
		}
		s.AccountDeviceCode = &AccountDeviceCodeView{UserCode: p.UserCode, VerificationURL: p.VerificationURL}
	case event.TopicUpdateProgress:
		p, ok := env.Payload.(event.UpdateProgress)
		if !ok || !s.UpdateApply.Active {
			return
		}
		if p.Version != "" && s.Update.Version != "" && p.Version != s.Update.Version {
			return
		}
		s.UpdateApply.Stage = p.Stage
		s.UpdateApply.Done = p.Done
		s.UpdateApply.Total = p.Total
		s.UpdateApply.SpeedBPS = p.SpeedBPS
	}
}

// applyConfigChanged 更新语言、主题与设置快照。
func (s *State) applyConfigChanged(p event.ConfigChanged) {
	if p.Language != "" {
		s.Settings.Language = p.Language
		s.Tr = i18n.New(p.Language)
	}
	if p.Theme != "" {
		s.Settings.ThemeName = p.Theme
		s.applyThemeName(p.Theme)
		s.reloadThemeEditorFor(p.Theme)
	}
	if p.DownloadSource != "" {
		s.Settings.DownloadSource = p.DownloadSource
	}
	s.syncSettingsDraft()
}

// applyThemeName 按主题名切换管理器主题；失败保留旧主题并记录错误。
func (s *State) applyThemeName(name string) {
	if s.Theme == nil {
		return
	}
	spec, ok := s.Themes[name]
	if !ok {
		return
	}
	if err := s.Theme.Set(spec); err != nil {
		s.LastError = s.tr(i18n.ErrorThemeApply) + ": " + err.Error()
	}
}

// syncSettingsDraft 用最新配置快照覆盖设置草稿。
func (s *State) syncSettingsDraft() {
	s.SettingsDraft = draftFromSettings(s.Settings)
	s.settingsSeen = s.Settings
}

// pushLog 写入环形缓冲并刷新最近日志快照。
func (s *State) pushLog(line LogLine) {
	if s.logs == nil {
		s.logs = NewLogRing(1000)
	}
	s.logs.Push(line)
	lines := s.logs.Lines()
	if len(lines) > recentLogLimit {
		lines = lines[len(lines)-recentLogLimit:]
	}
	s.RecentLog = append([]LogLine(nil), lines...)
}

// setRunning 更新指定实例的运行状态。
func (s *State) setRunning(name string, running bool) {
	for i := range s.Instances {
		if s.Instances[i].Name == name {
			s.Instances[i].Running = running
		}
	}
}
