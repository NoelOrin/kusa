package ui

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/field"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// switchRow 绘制「开关 + 标签」一行。
func (s *State) switchRow(c *ui.Context, value *bool, label i18n.Key) {
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		choice.Switch(c, value, choice.SwitchProps{})
		uiLabel(c, s.tr(label))
	})
}

// viewLaunchAdvanced 在启动设置卡片内绘制高级启动项。
func (s *State) viewLaunchAdvanced(c *ui.Context) {
	uiDivider(c)
	uiLabel(c, s.tr(i18n.SettingsAdvancedTitle))
	s.numberField(c, i18n.SettingsMemoryInitial, &s.SettingsDraft.MemoryInitialMB, 0, memory.MaxMemoryMB, 256)
	uiHint(c, s.tr(i18n.SettingsMemoryInitialHint))
	s.switchRow(c, &s.SettingsDraft.LockMemory, i18n.SettingsLockMemory)
	s.formField(c, i18n.SettingsCustomInfo, func() {
		field.Input(c, &s.SettingsDraft.CustomInfo, field.InputProps{Variant: field.InputFilled,
			Placeholder: s.tr(i18n.SettingsCustomInfoPlaceholder),
		})
	})
	s.formField(c, i18n.SettingsPreLaunchCommand, func() {
		field.Input(c, &s.SettingsDraft.PreLaunchCommand, field.InputProps{Variant: field.InputFilled,
			Placeholder: s.tr(i18n.SettingsPreLaunchCommandPlaceholder),
		})
	})
	s.switchRow(c, &s.SettingsDraft.PreLaunchWait, i18n.SettingsPreLaunchWait)
	s.formField(c, i18n.SettingsProcessPriority, func() {
		field.Select(c, &s.SettingsDraft.ProcessPriority, field.SelectProps{Variant: field.InputFilled,
			Options: []field.SelectOption{
				{Value: "normal", Label: s.tr(i18n.PriorityNormal)},
				{Value: "belowNormal", Label: s.tr(i18n.PriorityBelowNormal)},
				{Value: "aboveNormal", Label: s.tr(i18n.PriorityAboveNormal)},
				{Value: "high", Label: s.tr(i18n.PriorityHigh)},
				{Value: "realtime", Label: s.tr(i18n.PriorityRealtime)},
			},
		})
	})
	s.formField(c, i18n.SettingsIPStack, func() {
		field.Select(c, &s.SettingsDraft.IPStack, field.SelectProps{Variant: field.InputFilled,
			Options: []field.SelectOption{
				{Value: "default", Label: s.tr(i18n.IPStackDefault)},
				{Value: "ipv4", Label: s.tr(i18n.IPStackIPv4)},
				{Value: "ipv6", Label: s.tr(i18n.IPStackIPv6)},
			},
		})
	})
	s.formField(c, i18n.SettingsLauncherVisibility, func() {
		field.Select(c, &s.SettingsDraft.LauncherVisibility, field.SelectProps{Variant: field.InputFilled,
			Options: []field.SelectOption{
				{Value: "keep", Label: s.tr(i18n.VisibilityKeep)},
				{Value: "hideAndReopen", Label: s.tr(i18n.VisibilityHideReopen)},
				{Value: "minimizeAndReopen", Label: s.tr(i18n.VisibilityMinimizeReopen)},
			},
		})
	})
	s.formField(c, i18n.SettingsWindowTitle, func() {
		field.Input(c, &s.SettingsDraft.WindowTitle, field.InputProps{Variant: field.InputFilled,
			Placeholder: s.tr(i18n.SettingsWindowTitlePlaceholder),
		})
	})
	s.switchRow(c, &s.SettingsDraft.DisableCrashAnalysis, i18n.SettingsDisableCrashAnalysis)
}

// viewManageSettings 绘制管理页：下载性能、源策略、安装与社区行为。
func (s *State) viewManageSettings(c *ui.Context) {
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		s.numberField(c, i18n.SettingsMaxConcurrent, &s.SettingsDraft.MaxConcurrentDownloads, 1, 64, 1)
		s.numberField(c, i18n.SettingsMaxConnections, &s.SettingsDraft.MaxConnections, 0, 256, 1)
		s.numberField(c, i18n.SettingsSpeedLimit, &s.SettingsDraft.SpeedLimitKBps, 0, 1048576, 64)
	})
	uiDivider(c)
	s.formField(c, i18n.SettingsHTTPProtocol, func() {
		field.Select(c, &s.SettingsDraft.HTTPProtocol, field.SelectProps{Variant: field.InputFilled,
			Options: []field.SelectOption{
				{Value: "auto", Label: s.tr(i18n.SettingsHTTPProtocolAuto)},
				{Value: "http1.1", Label: s.tr(i18n.SettingsHTTPProtocol11)},
				{Value: "http2", Label: s.tr(i18n.SettingsHTTPProtocol2)},
			},
		})
	})
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
			uiLabel(c, s.tr(i18n.SettingsVersionSource))
			field.Select(c, &s.SettingsDraft.VersionSource, field.SelectProps{Variant: field.InputFilled,
				Options: []field.SelectOption{
					{Value: "official", Label: s.tr(i18n.SettingsVersionSourceOfficial)},
					{Value: "mirror-cn", Label: s.tr(i18n.SettingsVersionSourceMirror)},
				},
			})
		})
	})
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
			uiLabel(c, s.tr(i18n.SettingsModManageStyle))
			field.Select(c, &s.SettingsDraft.ModManageStyle, field.SelectProps{Variant: field.InputFilled,
				Options: []field.SelectOption{
					{Value: "filename", Label: s.tr(i18n.SettingsModManageStyleFilename)},
					{Value: "title", Label: s.tr(i18n.SettingsModManageStyleTitle)},
				},
			})
		})
	})
	s.formField(c, i18n.SettingsGameRoot, func() {
		field.Input(c, &s.SettingsDraft.GameRoot, field.InputProps{Variant: field.InputFilled,
			Placeholder: s.tr(i18n.SettingsGameRootPlaceholder),
		})
	})
	uiHint(c, s.tr(i18n.SettingsGameRootHint))
	s.switchRow(c, &s.SettingsDraft.AutoSelectInstance, i18n.SettingsAutoSelectInstance)
	s.switchRow(c, &s.SettingsDraft.AutoInstallDeps, i18n.SettingsAutoInstallDeps)
	s.saveRow(c)
}

// viewHomepageSettings 绘制启动页主页与界面行为设置。
func (s *State) viewHomepageSettings(c *ui.Context) {
	s.formField(c, i18n.SettingsHomepagePreset, func() {
		field.Select(c, &s.SettingsDraft.HomepagePreset, field.SelectProps{Variant: field.InputFilled,
			Options: []field.SelectOption{
				{Value: "standard", Label: s.tr(i18n.HomepagePresetStandard)},
				{Value: "news", Label: s.tr(i18n.HomepagePresetNews)},
				{Value: "minimal", Label: s.tr(i18n.HomepagePresetMinimal)},
				{Value: "custom", Label: s.tr(i18n.HomepagePresetCustom)},
			},
		})
	})
	if s.SettingsDraft.HomepagePreset == "custom" {
		s.formField(c, i18n.SettingsHomepageCustomPath, func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
				field.Input(c, &s.SettingsDraft.HomepageCustomPath, field.InputProps{Variant: field.InputFilled,
					Placeholder: s.tr(i18n.SettingsHomepageCustomPathPlaceholder),
				}).Grow(1).Basis(0)
				choose := uiButtonSecondary(c, s.tr(i18n.ActionChooseFile))
				if choose.Clicked() {
					s.chooseHomepageFile()
				}
			})
		})
	}
	ui.Divider(c)
	s.switchRow(c, &s.SettingsDraft.HomepageShowContinue, i18n.SettingsHomepageShowContinue)
	s.switchRow(c, &s.SettingsDraft.HomepageShowRecent, i18n.SettingsHomepageShowRecent)
	s.switchRow(c, &s.SettingsDraft.HomepageShowAnnouncement, i18n.SettingsHomepageShowAnnouncement)
	s.switchRow(c, &s.SettingsDraft.HomepageShowUpdate, i18n.SettingsHomepageShowUpdate)
	s.switchRow(c, &s.SettingsDraft.HomepageShowTips, i18n.SettingsHomepageShowTips)
	s.switchRow(c, &s.SettingsDraft.HomepageShowLogs, i18n.SettingsHomepageShowLogs)
	ui.Divider(c)
	s.switchRow(c, &s.SettingsDraft.ShowTrivia, i18n.SettingsShowTrivia)
	s.switchRow(c, &s.SettingsDraft.LockWindowSize, i18n.SettingsLockWindowSize)
	s.saveRow(c)
}

// viewNetworkSettings 绘制网络与代理设置卡片。
func (s *State) viewNetworkSettings(c *ui.Context) {
	s.formField(c, i18n.SettingsProxyMode, func() {
		field.Select(c, &s.SettingsDraft.ProxyMode, field.SelectProps{Variant: field.InputFilled,
			Options: []field.SelectOption{
				{Value: "system", Label: s.tr(i18n.SettingsProxyModeSystem)},
				{Value: "none", Label: s.tr(i18n.SettingsProxyModeNone)},
				{Value: "custom", Label: s.tr(i18n.SettingsProxyModeCustom)},
			},
		})
	})
	if s.SettingsDraft.ProxyMode == "custom" {
		s.formField(c, i18n.SettingsProxyURL, func() {
			field.Input(c, &s.SettingsDraft.ProxyURL, field.InputProps{Variant: field.InputFilled,
				Placeholder: s.tr(i18n.SettingsProxyURLPlaceholder),
			})
		})
		s.formField(c, i18n.SettingsProxyUsername, func() {
			field.Input(c, &s.SettingsDraft.ProxyUsername, field.InputProps{Variant: field.InputFilled})
		})
		s.formField(c, i18n.SettingsProxyPassword, func() {
			field.Input(c, &s.SettingsDraft.ProxyPassword, field.InputProps{Variant: field.InputFilled,
				Placeholder: s.tr(i18n.SettingsProxyPasswordPlaceholder),
			})
		})
		if s.SettingsDraft.ProxyHasPassword {
			uiHint(c, s.tr(i18n.SettingsProxyHasPasswordHint))
		}
	}
	s.switchRow(c, &s.SettingsDraft.DoH, i18n.SettingsDoH)
	s.saveRow(c)
}

// viewImportExportSettings 绘制配置导入/导出卡片。
func (s *State) viewImportExportSettings(c *ui.Context) {
	ui.Row(c).FillWidth().Gap(8).Children(func() {
		exportBtn := uiButtonSecondary(c, s.tr(i18n.SettingsExportConfig))
		if exportBtn.Clicked() {
			s.exportSettings()
		}
		importBtn := uiButtonSecondary(c, s.tr(i18n.SettingsImportConfig))
		if importBtn.Clicked() {
			s.importSettings()
		}
	})
}

// viewAboutExtra 绘制关于页的项目链接与运行环境卡片。
func (s *State) viewAboutExtra(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	uiCard(c, s.tr(i18n.AboutLinksTitle), func() {
		links := []struct {
			label i18n.Key
			url   string
		}{
			{i18n.AboutProject, kusaProjectURL},
			{i18n.AboutDocs, "https://noelorin.github.io/kusa/"},
			{i18n.AboutIssues, kusaIssuesURL},
		}
		for _, link := range links {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, s.tr(link.label)).FontSize(12).FontWeight(600).TextColor(tk.Text)
				ui.Text(c, link.url).FontSize(11.5).TextColor(tk.TextSecondary).Grow(1).Basis(0).SingleLine()
				open := uiButtonSecondary(c, s.tr(i18n.ActionOpenLink))
				if open.Clicked() {
					s.openURL(link.url)
				}
				copied := uiButtonSecondary(c, s.tr(i18n.ActionCopyLink))
				if copied.Clicked() {
					s.copyText(link.url)
				}
			})
		}
		uiDivider(c)
		s.detailRow(c, i18n.AboutLicense, s.tr(i18n.AboutLicenseName))
	})
	uiCard(c, s.tr(i18n.AboutBuildTitle), func() {
		s.detailRow(c, i18n.AboutPlatform, runtime.GOOS+"/"+runtime.GOARCH)
		s.detailRow(c, i18n.SetupVersionLabel, s.versionText())
	})
}

// viewFeedbackExt 绘制反馈页：提交入口与 GitHub issues 列表。
func (s *State) viewSetupFeedbackExt(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	s.loadFeedback(false)
	uiCard(c, s.tr(i18n.SetupFeedbackTitle), func() {
		uiValue(c, s.tr(i18n.SetupFeedbackBody))
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			submit := uiButton(c, s.tr(i18n.FeedbackSubmit), 32)
			if submit.Clicked() {
				s.openURL(kusaIssuesURL)
			}
			help := uiLinkButton(c, s.tr(i18n.NavHelp))
			if help.Clicked() {
				s.Select(PageHelp)
			}
		})
	})
	uiCard(c, s.tr(i18n.FeedbackListTitle), func() {
		switch {
		case s.feedbackLoading:
			uiHint(c, s.tr(i18n.FeedbackLoading))
		case s.feedbackErr != "":
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				uiHint(c, fmt.Sprintf("%s: %s", s.tr(i18n.FeedbackError), s.feedbackErr))
				retry := uiLinkButton(c, s.tr(i18n.ActionRetry))
				if retry.Clicked() {
					s.loadFeedback(true)
				}
			})
		case len(s.Feedback) == 0:
			uiHint(c, s.tr(i18n.FeedbackEmpty))
		default:
			for _, item := range s.Feedback {
				item := item
				ui.Column(c).FillWidth().Gap(3).Padding(8, 4, 8, 4).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						state := s.tr(i18n.FeedbackStateOpen)
						if strings.EqualFold(item.State, "closed") {
							state = s.tr(i18n.FeedbackStateClosed)
						}
						ui.Text(c, fmt.Sprintf("#%d", item.Number)).FontSize(11).TextColor(tk.TextTertiary)
						ui.Text(c, item.Title).FontSize(13).FontWeight(600).TextColor(tk.Text).Grow(1).Basis(0).SingleLine()
						ui.Text(c, state).FontSize(11).TextColor(tk.Primary).SingleLine()
						open := uiButtonSecondary(c, s.tr(i18n.FeedbackOpenIssue))
						if open.Clicked() && item.URL != "" {
							s.openURL(item.URL)
						}
					})
					meta := strings.Join(item.Labels, " · ")
					if item.UpdatedAt > 0 {
						if meta != "" {
							meta += " · "
						}
						meta += s.formatShortDateTime(time.UnixMilli(item.UpdatedAt))
					}
					if meta != "" {
						ui.Text(c, meta).FontSize(11).TextColor(tk.TextTertiary).SingleLine()
					}
				})
			}
		}
	})
}

// chooseHomepageFile 选择自定义主页 Markdown 文件。
func (s *State) chooseHomepageFile() {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectFile == nil {
			return errActionUnavailable
		}
		path, err := s.Commands.SelectFile(ctx)
		if err != nil || path == "" {
			return err
		}
		s.SettingsDraft.HomepageCustomPath = path
		return nil
	})
}

// exportSettings 选择路径并导出当前设置。
func (s *State) exportSettings() {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectSavePath == nil {
			return errActionUnavailable
		}
		dest, err := s.Commands.SelectSavePath(ctx, "kusa-settings.json")
		if err != nil || dest == "" {
			return err
		}
		if s.Commands.ExportSettings == nil {
			return errActionUnavailable
		}
		if err := s.Commands.ExportSettings(ctx, dest); err != nil {
			return err
		}
		s.toast(NoticeSuccess, s.tr(i18n.SettingsExportConfigSuccess), "")
		return nil
	})
}

// importSettings 选择文件、确认后导入设置。
func (s *State) importSettings() {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectFile == nil {
			return errActionUnavailable
		}
		path, err := s.Commands.SelectFile(ctx)
		if err != nil || path == "" {
			return err
		}
		s.askConfirm(ConfirmDialog{
			Title:        s.tr(i18n.SettingsImportConfigConfirmTitle),
			Body:         s.tr(i18n.SettingsImportConfigConfirmBody),
			ConfirmLabel: s.tr(i18n.ModalConfirm),
			Level:        NoticeWarning,
			OnConfirm: func() {
				s.spawn(func(ctx context.Context) error {
					if s.Commands.ImportSettings == nil {
						return errActionUnavailable
					}
					return s.Commands.ImportSettings(ctx, path)
				}, func(err error) {
					if err == nil {
						s.toast(NoticeSuccess, s.tr(i18n.SettingsImportConfigSuccess), "")
					}
				})
			},
		})
		return nil
	})
}

// loadFeedback 按需拉取 GitHub issues 反馈列表。
func (s *State) loadFeedback(force bool) {
	if s.Commands.ListFeedback == nil || s.feedbackLoading {
		return
	}
	if !force && (s.feedbackLoaded || s.feedbackTried) {
		return
	}
	s.feedbackTried = true
	s.feedbackLoading = true
	s.feedbackErr = ""
	var items []FeedbackItemView
	s.spawn(func(ctx context.Context) error {
		v, err := s.Commands.ListFeedback(ctx)
		if err == nil {
			items = v
		}
		return err
	}, func(err error) {
		s.feedbackLoading = false
		if err != nil {
			s.feedbackErr = err.Error()
			return
		}
		s.Feedback = items
		s.feedbackLoaded = true
	})
}
