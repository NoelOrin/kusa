package ui

import (
	"fmt"
	"path/filepath"
	"sort"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/field"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/theme"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// viewSetup 绘制设置标签下的所有子页。
func (s *State) viewSetup(c *ui.Context) {
	if !settingsEqual(s.Settings, s.settingsSeen) {
		s.syncSettingsDraft()
	}
	switch s.Page {
	case PageSetupLaunch:
		s.viewSetupLaunch(c)
	case PageSetupJava:
		s.viewSetupJava(c)
	case PageSetupGameManage:
		s.viewSetupGameManage(c)
	case PageSetupUI:
		s.viewSetupUI(c)
	case PageSetupLanguage:
		s.viewSetupLanguage(c)
	case PageSetupMisc:
		s.viewSetupMisc(c)
	case PageSetupAbout:
		s.viewSetupAbout(c)
	case PageSetupUpdate:
		s.viewSetupUpdate(c)
	case PageSetupFeedback:
		s.viewSetupFeedback(c)
	case PageSetupLog:
		s.viewLogContent(c)
	}
}

// viewSetupLaunch 绘制启动选项子页：当前实例与启动入口。
func (s *State) viewSetupLaunch(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	uiCard(c, s.tr(i18n.SetupLaunchTitle), func() {
		inst, ok := s.selectedInstanceView()
		if !ok {
			uiHint(c, s.tr(i18n.SetupNoInstance))
			btn := uiButton(c, s.tr(i18n.ActionDownloadGame), 32)
			if btn.Clicked() {
				s.SelectTab(TabDownload)
			}
			return
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			uiAvatar(c, inst.Name, 44)
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				ui.Text(c, inst.Name).FontSize(15).FontWeight(600).TextColor(tk.Text).SingleLine()
				uiValue(c, instanceVersionLine(inst))
			})
			if inst.Running {
				ui.Text(c, s.tr(i18n.LabelRunning)).FontSize(12).FontWeight(600).TextColor(tk.Primary)
			}
		})
		uiDivider(c)
		s.detailRow(c, i18n.SetupInstance, inst.Name)
		ui.Row(c).FillWidth().Children(func() {
			btn := uiPlayButton(c, s.tr(i18n.ActionLaunch), 32)
			if btn.Clicked() {
				s.launchSelected()
			}
		})
	})

	uiCard(c, s.tr(i18n.SetupLaunchDefaultsTitle), func() {
		s.formField(c, i18n.SettingsMemoryMode, func() {
			field.Select(c, &s.SettingsDraft.MemoryMode, field.SelectProps{Variant: field.InputFilled,
				Options: []field.SelectOption{
					{Value: memory.GlobalModeAuto, Label: s.tr(i18n.SettingsMemoryAuto)},
					{Value: memory.GlobalModeManual, Label: s.tr(i18n.SettingsMemoryManual)},
				},
			})
		})
		if s.SettingsDraft.MemoryMode == memory.GlobalModeManual {
			s.memorySlider(c, i18n.SettingsMemoryManualMB, &s.SettingsDraft.DefaultMemoryMB)
			uiHint(c, s.tr(i18n.SettingsMemorySliderHint))
		} else {
			uiHint(c, s.tr(i18n.SettingsMemoryHint))
		}
		res := s.settingsMemoryResolution()
		s.memorySummaryBox(c, fmt.Sprintf(s.tr(i18n.SettingsMemoryPreview), res.MemoryMB), res)
		uiDivider(c)
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			s.numberField(c, i18n.SettingsWindowWidth, &s.SettingsDraft.WindowWidth, 0, 16384, 1)
			s.numberField(c, i18n.SettingsWindowHeight, &s.SettingsDraft.WindowHeight, 0, 16384, 1)
		})
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			choice.Switch(c, &s.SettingsDraft.Fullscreen, choice.SwitchProps{})
			uiLabel(c, s.tr(i18n.SettingsFullscreen))
		})
		s.formField(c, i18n.SettingsAutoJoinServer, func() {
			field.Input(c, &s.SettingsDraft.AutoJoinServer, field.InputProps{Variant: field.InputFilled, Placeholder: s.tr(i18n.SettingsAutoJoinServerPlaceholder)})
		})
		uiHint(c, s.tr(i18n.SettingsAutoJoinServerHint))
		s.formField(c, i18n.SettingsExtraJVM, func() {
			field.Input(c, &s.SettingsDraft.ExtraJVM, field.InputProps{Variant: field.InputFilled, Placeholder: s.tr(i18n.SettingsExtraJVMPlaceholder)})
		})
		s.formField(c, i18n.SettingsExtraGame, func() {
			field.Input(c, &s.SettingsDraft.ExtraGame, field.InputProps{Variant: field.InputFilled, Placeholder: s.tr(i18n.SettingsExtraGamePlaceholder)})
		})
		s.formField(c, i18n.SettingsMsAuthFlow, func() {
			field.Select(c, &s.SettingsDraft.MsAuthFlow, field.SelectProps{Variant: field.InputFilled,
				Options: []field.SelectOption{
					{Value: config.MsAuthFlowDeviceCode, Label: s.tr(i18n.MsAuthFlowDeviceCode)},
					{Value: config.MsAuthFlowAuthCode, Label: s.tr(i18n.MsAuthFlowAuthCode)},
				},
			})
		})
		uiHint(c, s.tr(i18n.SetupLaunchInheritHint))
		s.viewLaunchAdvanced(c)
		s.saveRow(c)
	})
}

// viewSetupJava 绘制 Java 管理子页：默认 Java、运行时列表与下载。
func (s *State) viewSetupJava(c *ui.Context) {
	s.loadJava()
	tk := lobetheme.TokensOf(c)
	isDefault := func(rt JavaView) bool {
		return s.Settings.JavaPath != "" && filepath.Clean(s.Settings.JavaPath) == filepath.Clean(rt.Path)
	}
	uiCard(c, s.tr(i18n.JavaDefaultTitle), func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.SetupJavaPath))
				field.Input(c, &s.SettingsDraft.JavaPath, field.InputProps{Variant: field.InputFilled,
					Placeholder: s.tr(i18n.SetupJavaPlaceholder),
				})
			})
			choose := uiButtonSecondary(c, s.tr(i18n.ActionChooseFile))
			if choose.Clicked() {
				s.chooseJavaPath()
			}
		})
		s.saveRow(c)
	})

	uiCard(c, s.tr(i18n.JavaManageTitle), func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, s.tr(i18n.JavaDetected)).FontSize(13).FontWeight(600).TextColor(tk.Text).Grow(1).Basis(0).SingleLine()
			refresh := uiButtonSecondary(c, s.tr(i18n.ActionRefreshJava))
			if refresh.Clicked() {
				s.refreshJava()
			}
			add := uiButtonSecondary(c, s.tr(i18n.JavaAdd))
			if add.Clicked() {
				s.addJava()
			}
		})
		uiHint(c, s.tr(i18n.JavaAddHint))
		switch {
		case s.javaLoading:
			uiHint(c, s.tr(i18n.CompSearching))
		case len(s.JavaRuntimes) == 0:
			uiHint(c, s.tr(i18n.JavaNone))
		default:
			badge := func(label string, primary bool) {
				color := tk.TextTertiary
				if primary {
					color = tk.Primary
				}
				ui.Text(c, label).FontSize(10.5).FontWeight(600).TextColor(color).SingleLine()
			}
			for _, rt := range s.JavaRuntimes {
				rt := rt
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
							meta := fmt.Sprintf("Java %d", rt.Major)
							if rt.Version != "" {
								meta += " · " + rt.Version
							}
							if rt.Vendor != "" {
								meta += " · " + rt.Vendor
							}
							if rt.Bits > 0 {
								meta += " · " + fmt.Sprintf(s.tr(i18n.JavaBitsFmt), rt.Bits)
							}
							ui.Text(c, meta).FontSize(13).TextColor(tk.Text).SingleLine()
							if isDefault(rt) {
								badge(s.tr(i18n.JavaBadgeDefault), true)
							}
							switch rt.Source {
							case JavaSourceManaged:
								badge(s.tr(i18n.JavaBadgeManaged), false)
							case JavaSourceManual:
								badge(s.tr(i18n.JavaBadgeManual), false)
							default:
								badge(s.tr(i18n.JavaBadgeSystem), false)
							}
						})
						ui.Text(c, rt.Path).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
					})
					if !isDefault(rt) {
						set := uiButtonSecondary(c, s.tr(i18n.JavaSetDefault))
						if set.Clicked() {
							s.setDefaultJava(rt.Path)
						}
					}
					switch rt.Source {
					case JavaSourceManaged:
						del := uiButtonSecondary(c, s.tr(i18n.ActionDelete))
						if del.Clicked() {
							s.confirmRemoveJava(rt)
						}
					case JavaSourceManual:
						rm := uiButtonSecondary(c, s.tr(i18n.JavaRemove))
						if rm.Clicked() {
							s.confirmRemoveJava(rt)
						}
					}
				})
			}
		}
		uiDivider(c)
		uiLabel(c, s.tr(i18n.JavaDownload))
		if tasks := s.runningJavaTasks(); len(tasks) > 0 {
			for _, task := range tasks {
				task := task
				ui.Column(c).FillWidth().Gap(3).Padding(9, 11, 9, 11).Radius(12).Background(tk.FillTertiary).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, task.Name).FontSize(13).FontWeight(600).TextColor(tk.Text).Grow(1).Basis(0).SingleLine()
						if task.CanCancel {
							if btn := uiButtonSecondary(c, s.tr(i18n.ActionCancel)); btn.Clicked() {
								s.cancelTask(task.ID)
							}
						}
					})
					meta := task.Step
					if task.Total > 0 {
						meta += fmt.Sprintf(" · %.0f%%", float64(task.Done)/float64(task.Total)*100)
					}
					if task.SpeedBPS > 0 {
						meta += " · " + formatBytes(int64(task.SpeedBPS)) + "/s"
					}
					if meta != "" {
						ui.Text(c, meta).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
					}
					if task.Total > 0 {
						uiProgressBar(c, float32(task.Done)/float32(task.Total))
					}
				})
			}
		} else {
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				for _, major := range []int{8, 17, 21} {
					major := major
					btn := uiButtonSecondary(c, fmt.Sprintf("%s Java %d", s.tr(i18n.JavaDownloadAction), major))
					if btn.Clicked() {
						s.installJava(major)
					}
				}
			})
		}
		uiHint(c, s.tr(i18n.JavaDownloadHint))
	})
}

// viewSetupGameManage 绘制游戏管理子页：下载性能。
func (s *State) viewSetupGameManage(c *ui.Context) {
	uiCard(c, s.tr(i18n.SetupGameManageDownload), func() {
		s.viewManageSettings(c)
	})
	uiCard(c, s.tr(i18n.SettingsMaintenance), func() {
		uiHint(c, s.tr(i18n.SettingsMaintenanceCleanHint))
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			clean := uiButtonSecondary(c, s.tr(i18n.ActionClean))
			if clean.Clicked() {
				s.cleanProcesses()
			}
		})
	})
}

// viewSetupUI 绘制个性化子页：主题。
func (s *State) viewSetupUI(c *ui.Context) {
	s.ensureThemeEditor()
	uiCard(c, s.tr(i18n.SettingsTheme), func() {
		s.themeControl(c)
		s.saveRow(c)
	})
	uiCard(c, s.tr(i18n.SettingsFont), func() {
		s.formField(c, i18n.SettingsFontFamily, func() {
			field.Select(c, &s.SettingsDraft.FontFamily, field.SelectProps{Variant: field.InputFilled,
				Options: s.fontFamilyOptions(),
			})
		})
		uiHint(c, s.tr(i18n.SettingsFontHint))
		s.saveRow(c)
	})
	uiCard(c, s.tr(i18n.ThemeCustomTitle), func() {
		s.viewThemeEditor(c)
	})
	uiCard(c, s.tr(i18n.SettingsHomepageTitle), func() {
		s.viewHomepageSettings(c)
	})
	uiCard(c, s.tr(i18n.SettingsHiddenPagesTitle), func() {
		s.viewHiddenPagesSettings(c)
	})
}

// viewSetupLanguage 绘制语言子页。
func (s *State) viewSetupLanguage(c *ui.Context) {
	uiCard(c, s.tr(i18n.SetupLanguageTitle), func() {
		s.switchRow(c, &s.SettingsDraft.LanguageAuto, i18n.SettingsLanguageAuto)
		uiHint(c, s.tr(i18n.SettingsLanguageAutoHint))
		if !s.SettingsDraft.LanguageAuto {
			field.Select(c, &s.SettingsDraft.Language, field.SelectProps{Variant: field.InputFilled,
				Options: []field.SelectOption{
					{Value: i18n.LangChinese, Label: s.tr(i18n.LabelLanguageZh)},
					{Value: i18n.LangEnglish, Label: s.tr(i18n.LabelLanguageEn)},
				},
			})
		}
		s.formField(c, i18n.SettingsRegionFormat, func() {
			field.Select(c, &s.SettingsDraft.RegionFormat, field.SelectProps{Variant: field.InputFilled,
				Options: []field.SelectOption{
					{Value: "", Label: s.tr(i18n.SettingsRegionFormatSystem)},
					{Value: "language", Label: s.tr(i18n.SettingsRegionFormatLanguage)},
					{Value: "zh-CN", Label: s.tr(i18n.SettingsRegionFormatZh)},
					{Value: "en-US", Label: s.tr(i18n.SettingsRegionFormatEn)},
				},
			})
		})
		s.saveRow(c)
	})
}

// viewSetupMisc 绘制杂项子页：游戏资源获取行为。
func (s *State) viewSetupMisc(c *ui.Context) {
	uiCard(c, s.tr(i18n.SetupGameManageSource), func() {
		s.formField(c, i18n.SettingsDownloadSource, func() {
			field.Select(c, &s.SettingsDraft.DownloadSource, field.SelectProps{Variant: field.InputFilled,
				Options: []field.SelectOption{
					{Value: "official", Label: s.tr(i18n.SettingsDownloadSourceOfficial)},
					{Value: "mirror-cn", Label: s.tr(i18n.SettingsDownloadSourceMirrorCN)},
				},
			})
		})
		s.formField(c, i18n.SettingsDownloadMirrors, func() {
			field.TextArea(c, &s.SettingsDraft.DownloadMirrors, field.TextAreaProps{Variant: field.InputFilled,
				MinRows: 2, MaxRows: 4,
				Placeholder: s.tr(i18n.SettingsDownloadMirrorsPlaceholder),
			}).FillWidth()
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			choice.Switch(c, &s.SettingsDraft.PreferMojang, choice.SwitchProps{})
			uiLabel(c, s.tr(i18n.SettingsPreferMojang))
		})
		s.formField(c, i18n.SettingsAnnouncementURL, func() {
			field.Input(c, &s.SettingsDraft.AnnouncementURL, field.InputProps{Variant: field.InputFilled,
				Placeholder: s.tr(i18n.SettingsAnnouncementURLPlaceholder),
			})
		})
		s.formField(c, i18n.SettingsUpdateFeedURL, func() {
			field.Input(c, &s.SettingsDraft.UpdateFeedURL, field.InputProps{Variant: field.InputFilled,
				Placeholder: s.tr(i18n.SettingsUpdateFeedURLPlaceholder),
			})
		})
		s.formField(c, i18n.SettingsUpdateDevFeedURL, func() {
			field.Input(c, &s.SettingsDraft.UpdateDevFeedURL, field.InputProps{Variant: field.InputFilled,
				Placeholder: s.tr(i18n.SettingsUpdateDevFeedURLPlaceholder),
			})
		})
		s.formField(c, i18n.SettingsUpdatePublicKey, func() {
			field.TextArea(c, &s.SettingsDraft.UpdatePublicKey, field.TextAreaProps{Variant: field.InputFilled,
				MinRows: 2, MaxRows: 4,
				Placeholder: s.tr(i18n.SettingsUpdatePublicKeyPlaceholder),
			}).FillWidth()
		})
		s.saveRow(c)
	})
	uiCard(c, s.tr(i18n.SettingsNetworkTitle), func() {
		s.viewNetworkSettings(c)
	})
	uiCard(c, s.tr(i18n.SettingsImportExportTitle), func() {
		s.viewImportExportSettings(c)
	})
}

// viewSetupAbout 绘制软件信息子页。
func (s *State) viewSetupAbout(c *ui.Context) {
	uiCard(c, s.tr(i18n.SetupAboutTitle), func() {
		tk := lobetheme.TokensOf(c)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			brandSeal(c, 44)
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				brandWordmark(c, 3, tk.Text)
				ui.Text(c, s.tr(i18n.AboutBodyLong)).FontSize(11.5).TextColor(tk.TextSecondary).LineHeight(1.7)
				ui.Text(c, s.tr(i18n.BrandTagline)).FontSize(11.5).
					TextColor(tk.TextTertiary).SingleLine()
			})
		})
		s.detailRow(c, i18n.SetupVersionLabel, s.versionText())
		link := uiLinkButton(c, s.tr(i18n.NavHelp))
		if link.Clicked() {
			s.Select(PageHelp)
		}
	})
	s.viewAboutExtra(c)
}

// viewSetupUpdate 绘制软件更新子页。
func (s *State) viewSetupUpdate(c *ui.Context) {
	uiCard(c, s.tr(i18n.SetupUpdateTitle), func() {
		s.updateChannelRow(c)
		uiDivider(c)
		switch {
		case s.UpdateChecking:
			uiValue(c, s.tr(i18n.SetupUpdateChecking))
		case s.UpdateApply.Active:
			if s.Update.Available {
				uiLabel(c, s.tr(i18n.HomeUpdateAvailable)+" "+s.Update.Version)
			}
			uiValue(c, s.updateApplyStageText())
		case s.UpdateCheckErr != "":
			uiValue(c, s.tr(i18n.ErrorLabel)+": "+s.UpdateCheckErr)
		case s.UpdateApply.Ready:
			if s.Update.Available {
				uiLabel(c, s.tr(i18n.HomeUpdateAvailable)+" "+s.Update.Version)
			}
			uiValue(c, s.tr(i18n.SetupUpdateReady))
		case s.Update.Available:
			uiLabel(c, s.tr(i18n.HomeUpdateAvailable)+" "+s.Update.Version)
			if s.Update.Notes != "" {
				uiValue(c, s.Update.Notes)
			}
			if s.UpdateApply.Err != "" {
				uiValue(c, s.tr(i18n.SetupUpdateApplyFailed)+": "+s.UpdateApply.Err)
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				if s.Update.URL != "" {
					open := uiButtonSecondary(c, s.tr(i18n.SetupUpdateOpenDownload))
					if open.Clicked() {
						s.openURL(s.Update.URL)
					}
				}
				install := uiButton(c, s.tr(i18n.SetupUpdateInstall), 32)
				if install.Clicked() {
					s.applyUpdate()
				}
			})
		case s.UpdateChecked:
			uiValue(c, s.tr(i18n.SetupUpdateNoUpdate))
		default:
			uiValue(c, s.tr(i18n.SetupUpdateIdle))
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			label := s.tr(i18n.SetupUpdateCheck)
			if s.UpdateChecking {
				label = s.tr(i18n.SetupUpdateChecking)
			}
			btn := uiButton(c, label, 32)
			if btn.Clicked() {
				s.checkUpdate()
			}
		})
	})
}

// updateChannelRow 绘制稳定版 / 开发版更新渠道选择，并持久化选择。
func (s *State) updateChannelRow(c *ui.Context) {
	uiLabel(c, s.tr(i18n.SetupUpdateChannel))
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		current := s.SettingsDraft.UpdateChannel
		if current == "" {
			current = "stable"
		}
		stableLabel := s.tr(i18n.SetupUpdateChannelStable)
		if current == "stable" {
			btn := uiButton(c, stableLabel, 32)
			if btn.Clicked() {
				s.switchUpdateChannel("stable")
			}
		} else {
			btn := uiButtonSecondary(c, stableLabel)
			if btn.Clicked() {
				s.switchUpdateChannel("stable")
			}
		}
		devLabel := s.tr(i18n.SetupUpdateChannelDev)
		if current == "dev" {
			btn := uiButton(c, devLabel, 32)
			if btn.Clicked() {
				s.switchUpdateChannel("dev")
			}
		} else {
			btn := uiButtonSecondary(c, devLabel)
			if btn.Clicked() {
				s.switchUpdateChannel("dev")
			}
		}
	})
	uiHint(c, s.tr(i18n.SetupUpdateChannelHint))
}

// switchUpdateChannel 切换更新渠道，保存配置并清空旧的检查结果。
func (s *State) switchUpdateChannel(channel string) {
	if s.UpdateChecking || s.UpdateApply.Active || s.SettingsDraft.UpdateChannel == channel {
		return
	}
	s.SettingsDraft.UpdateChannel = channel
	s.Update = UpdateView{}
	s.UpdateChecked = false
	s.UpdateCheckErr = ""
	s.UpdateApply = UpdateApplyView{}
	s.saveSettings()
}

// updateApplyStageText 把更新应用阶段转成带下载进度的展示文案。
func (s *State) updateApplyStageText() string {
	switch s.UpdateApply.Stage {
	case event.UpdateStageVerifying:
		return s.tr(i18n.SetupUpdateVerifying)
	case event.UpdateStageInstalling:
		return s.tr(i18n.SetupUpdateInstalling)
	default:
		text := s.tr(i18n.SetupUpdateDownloading)
		if s.UpdateApply.Total > 0 {
			pct := s.UpdateApply.Done * 100 / s.UpdateApply.Total
			if pct < 0 {
				pct = 0
			}
			if pct > 100 {
				pct = 100
			}
			text += fmt.Sprintf(" %d%%", pct)
		}
		return text
	}
}

// viewSetupFeedback 绘制反馈子页。
func (s *State) viewSetupFeedback(c *ui.Context) {
	s.viewSetupFeedbackExt(c)
}

// numberField 绘制「标签 + 数字输入」的一列。
func (s *State) numberField(c *ui.Context, labelKey i18n.Key, value *float64, min, max, step float64) {
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		uiLabel(c, s.tr(labelKey)).SingleLine()
		field.InputNumber(c, value, field.InputNumberProps{Variant: field.InputFilled,
			Min: min, Max: max, Step: step, Precision: 0,
		}).FillWidth()
	})
}

// saveRow 绘制设置页底部的保存按钮与提示。
func (s *State) saveRow(c *ui.Context) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
		btn := uiButton(c, s.tr(i18n.ActionSave), 32)
		if btn.Clicked() {
			s.saveSettings()
		}
		uiHint(c, s.tr(i18n.SetupSaveHint))
	})
}

// themeControl 绘制主题选择：内置色板按固定顺序排列，自定义主题按名排在后面；
// 每个选项显示主色色块与展示名，点选后写回设置草稿，保存后生效。
func (s *State) themeControl(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	ui.Row(c).FillWidth().Wrap().Gap(7).Children(func() {
		for _, spec := range s.themeOptions() {
			selected := s.SettingsDraft.ThemeName == spec.Name
			b := ui.ButtonBase(c).Row().Height(36).Padding(0, 10, 0, 9).Gap(7).Radius(12).
				Border(1, tk.BorderSecondary).Background(tk.BgContainer).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).Transition(motion.Fade)
			textColor, weight := tk.Text, 500
			switch {
			case selected:
				b = b.Border(1, tk.Primary).Background(tk.PrimaryFillQuaternary).
					Shadow(0, 5, 12, -6, tint(tk.Primary, 0.38))
				textColor, weight = tk.PrimaryTextActive, 600
			case b.Hovered():
				b = b.Border(1, tk.Border).Background(tk.PrimaryFillQuaternary)
			}
			fg := b.AnimateColor("chip-fg", textColor, motion.ThemeColor)
			b.Children(func() {
				ui.Row(c).Size(18, 18).Radius(6).Shrink(0).Background(themeSwatch(spec, tk.TextTertiary))
				ui.Text(c, s.themeLabel(spec.Name)).FontSize(11.5).FontWeight(weight).
					LetterSpacing(0.4).TextColor(fg).SingleLine()
			})
			if b.Clicked() {
				s.SettingsDraft.ThemeName = spec.Name
				s.loadThemeEditor(spec)
			}
			motion.Pressable(b)
		}
	})
}

// themeOptions 返回主题选择顺序：内置色板在前（默认主题最前），
// 再是中性 default，最后是用户自定义主题（按名排序）。
func (s *State) themeOptions() []theme.Theme {
	out := make([]theme.Theme, 0, len(s.Themes))
	seen := make(map[string]bool, len(s.Themes))
	add := func(name string) {
		if spec, ok := s.Themes[name]; ok && !seen[name] {
			seen[name] = true
			out = append(out, spec)
		}
	}
	for _, preset := range theme.Presets() {
		add(preset.Name)
	}
	add("default")
	rest := make([]string, 0, len(s.Themes))
	for name := range s.Themes {
		if !seen[name] {
			rest = append(rest, name)
		}
	}
	sort.Strings(rest)
	for _, name := range rest {
		add(name)
	}
	return out
}

// themeLabel 返回主题的展示名；自定义主题沿用主题名。
func (s *State) themeLabel(name string) string {
	switch name {
	case "kusa":
		return s.tr(i18n.ThemeKusa)
	case "shu":
		return s.tr(i18n.ThemeShu)
	case "ai":
		return s.tr(i18n.ThemeAi)
	case "matcha":
		return s.tr(i18n.ThemeMatcha)
	case "yamabuki":
		return s.tr(i18n.ThemeYamabuki)
	case "fuji":
		return s.tr(i18n.ThemeFuji)
	case "sakura":
		return s.tr(i18n.ThemeSakura)
	case "sumi":
		return s.tr(i18n.ThemeSumi)
	case "tokiwa":
		return s.tr(i18n.ThemeTokiwa)
	case "default":
		return s.tr(i18n.ThemeNeutral)
	default:
		return name
	}
}

// themeSwatch 取主题的代表色：优先品牌色，其次覆写的 Primary，
// 都没有（如中性 default）时回退到传入的中性色。
func themeSwatch(spec theme.Theme, fallback ui.Color) ui.Color {
	if spec.Brand != "" {
		return ui.Hex(spec.Brand)
	}
	if primary := spec.Overrides["Primary"]; primary != "" {
		return ui.Hex(primary)
	}
	return fallback
}

// fontFamilyOptions 返回界面字体下拉选项：默认（内置字体）加上系统与已注册的字体族。
func (s *State) fontFamilyOptions() []field.SelectOption {
	if s.fontFamilies == nil {
		for _, f := range ui.FontFamilies() {
			if f.Name != "" {
				s.fontFamilies = append(s.fontFamilies, f.Name)
			}
		}
	}
	opts := make([]field.SelectOption, 0, len(s.fontFamilies)+1)
	opts = append(opts, field.SelectOption{Value: "", Label: s.tr(i18n.SettingsFontDefault)})
	for _, name := range s.fontFamilies {
		opts = append(opts, field.SelectOption{Value: name, Label: name})
	}
	return opts
}
