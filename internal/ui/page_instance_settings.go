package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// viewInstanceSettings 绘制实例设置页：基本设置、导出/删除/重命名与 mod 列表。
func (s *State) viewInstanceSettings(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	inst, ok := s.selectedInstanceView()
	if !ok {
		uiCard(c, s.tr(i18n.NavInstanceSettings), func() {
			uiHint(c, s.tr(i18n.InstancesSelectHint))
		})
		return
	}
	if inst != s.instanceSettingsSeen {
		s.InstanceSettingsDraft = draftFromInstance(inst)
		s.instanceSettingsSeen = inst
		s.instanceModsFor = ""
		s.instancePacksFor = ""
		s.instanceShotsFor = ""
		s.ShotSelected = ""
		s.shotBitmap = nil
		s.ModSearch = ""
	}
	s.loadInstanceMods()
	s.loadInstancePacks()
	s.loadInstanceScreenshots()

	uiCard(c, s.tr(i18n.InstanceSettingsTitle), func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			uiAvatar(c, inst.Name, 40)
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				ui.Text(c, inst.Name).FontSize(15).FontWeight(600).TextColor(tk.Text).SingleLine()
				uiValue(c, instanceVersionLine(inst))
			})
			if inst.Running {
				ui.Text(c, s.tr(i18n.LabelRunning)).FontSize(12).FontWeight(600).TextColor(tk.Primary)
			}
		})
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.InstancesVersion)).SingleLine()
				uiValue(c, instanceVersionLine(inst))
			})
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.InstanceMemoryMode)).SingleLine()
				field.Select(c, &s.InstanceSettingsDraft.MemoryMode, field.SelectProps{Variant: field.InputFilled,
					Options: []field.SelectOption{
						{Value: memory.InstanceFollow, Label: s.tr(i18n.InstanceMemoryFollow)},
						{Value: memory.InstanceAuto, Label: s.tr(i18n.InstanceMemoryAuto)},
						{Value: memory.InstanceCustom, Label: s.tr(i18n.InstanceMemoryCustom)},
					},
				})
			})
		})
		if s.InstanceSettingsDraft.MemoryMode == memory.InstanceCustom {
			s.memorySlider(c, i18n.InstanceMemoryCustomMB, &s.InstanceSettingsDraft.MemoryMB)
			uiHint(c, s.tr(i18n.SettingsMemorySliderHint))
		}
		res := s.instanceMemoryResolution(inst)
		s.memorySummaryBox(c, fmt.Sprintf(s.tr(i18n.InstanceMemoryEffective), res.MemoryMB), res)
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			choice.Switch(c, &s.InstanceSettingsDraft.Isolated, choice.SwitchProps{})
			uiLabel(c, s.tr(i18n.InstanceIsolated))
		})
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.SetupJavaPath))
				field.Input(c, &s.InstanceSettingsDraft.JavaPath, field.InputProps{Variant: field.InputFilled, Placeholder: s.tr(i18n.SetupJavaPlaceholder)})
			})
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.InstanceGPU))
				field.Select(c, &s.InstanceSettingsDraft.GPUPreference, field.SelectProps{Variant: field.InputFilled,
					Options: []field.SelectOption{
						{Value: "auto", Label: s.tr(i18n.InstanceGPUAuto)},
						{Value: "high", Label: s.tr(i18n.InstanceGPUHigh)},
						{Value: "integrated", Label: s.tr(i18n.InstanceGPUIntegrated)},
					},
				})
			})
		})
		s.formField(c, i18n.InstanceExtraJVM, func() {
			field.Input(c, &s.InstanceSettingsDraft.ExtraJVM, field.InputProps{Variant: field.InputFilled, Placeholder: s.tr(i18n.InstanceExtraJVMPlaceholder)})
		})
		s.formField(c, i18n.InstanceExtraGame, func() {
			field.Input(c, &s.InstanceSettingsDraft.ExtraGame, field.InputProps{Variant: field.InputFilled, Placeholder: s.tr(i18n.InstanceExtraGamePlaceholder)})
		})
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			s.numberField(c, i18n.InstanceWindowWidth, &s.InstanceSettingsDraft.WindowWidth, 0, 16384, 1)
			s.numberField(c, i18n.InstanceWindowHeight, &s.InstanceSettingsDraft.WindowHeight, 0, 16384, 1)
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.InstanceFullscreen)).SingleLine()
				field.Select(c, &s.InstanceSettingsDraft.Fullscreen, field.SelectProps{Variant: field.InputFilled,
					Options: []field.SelectOption{
						{Value: FullscreenInherit, Label: s.tr(i18n.InstanceFullscreenInherit)},
						{Value: FullscreenOn, Label: s.tr(i18n.InstanceFullscreenOn)},
						{Value: FullscreenOff, Label: s.tr(i18n.InstanceFullscreenOff)},
					},
				})
			})
		})
		s.formField(c, i18n.InstanceAutoJoinServer, func() {
			field.Input(c, &s.InstanceSettingsDraft.AutoJoinServer, field.InputProps{Variant: field.InputFilled, Placeholder: s.tr(i18n.InstanceAutoJoinServerPlaceholder)})
		})
		uiDivider(c)
		uiLabel(c, s.tr(i18n.SettingsAdvancedTitle))
		s.numberField(c, i18n.SettingsMemoryInitial, &s.InstanceSettingsDraft.MemoryInitialMB, 0, memory.MaxMemoryMB, 256)
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			s.triStateSelect(c, i18n.SettingsLockMemory, &s.InstanceSettingsDraft.LockMemory)
			s.formField(c, i18n.SettingsProcessPriority, func() {
				field.Select(c, &s.InstanceSettingsDraft.ProcessPriority, field.SelectProps{Variant: field.InputFilled,
					Options: []field.SelectOption{
						{Value: "", Label: s.tr(i18n.InstanceFullscreenInherit)},
						{Value: "normal", Label: s.tr(i18n.PriorityNormal)},
						{Value: "belowNormal", Label: s.tr(i18n.PriorityBelowNormal)},
						{Value: "aboveNormal", Label: s.tr(i18n.PriorityAboveNormal)},
						{Value: "high", Label: s.tr(i18n.PriorityHigh)},
						{Value: "realtime", Label: s.tr(i18n.PriorityRealtime)},
					},
				})
			})
		})
		s.formField(c, i18n.SettingsCustomInfo, func() {
			field.Input(c, &s.InstanceSettingsDraft.CustomInfo, field.InputProps{Variant: field.InputFilled, Placeholder: s.tr(i18n.SettingsCustomInfoPlaceholder)})
		})
		s.formField(c, i18n.SettingsPreLaunchCommand, func() {
			field.Input(c, &s.InstanceSettingsDraft.PreLaunchCommand, field.InputProps{Variant: field.InputFilled, Placeholder: s.tr(i18n.SettingsPreLaunchCommandPlaceholder)})
		})
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			s.triStateSelect(c, i18n.SettingsPreLaunchWait, &s.InstanceSettingsDraft.PreLaunchWait)
			s.triStateSelect(c, i18n.SettingsDisableCrashAnalysis, &s.InstanceSettingsDraft.DisableCrashAnalysis)
		})
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			s.formField(c, i18n.SettingsIPStack, func() {
				field.Select(c, &s.InstanceSettingsDraft.IPStack, field.SelectProps{Variant: field.InputFilled,
					Options: []field.SelectOption{
						{Value: "", Label: s.tr(i18n.InstanceFullscreenInherit)},
						{Value: "default", Label: s.tr(i18n.IPStackDefault)},
						{Value: "ipv4", Label: s.tr(i18n.IPStackIPv4)},
						{Value: "ipv6", Label: s.tr(i18n.IPStackIPv6)},
					},
				})
			})
			s.formField(c, i18n.SettingsWindowTitle, func() {
				field.Input(c, &s.InstanceSettingsDraft.WindowTitle, field.InputProps{Variant: field.InputFilled, Placeholder: s.tr(i18n.SettingsWindowTitlePlaceholder)})
			})
		})
		uiHint(c, s.tr(i18n.InstanceInheritHint))
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			save := uiButton(c, s.tr(i18n.ActionSaveSettings), 32)
			if save.Clicked() {
				s.saveInstanceSettings()
			}
			launch := uiButtonSecondary(c, s.tr(i18n.ActionLaunch))
			if launch.Clicked() {
				s.SelectedInstance = inst.Name
				s.launchInstance(inst.Name)
			}
			openDir := uiButtonSecondary(c, s.tr(i18n.ActionOpenFolder))
			if openDir.Clicked() {
				s.SelectedInstance = inst.Name
				s.openInstanceDir()
			}
			savesBtn := uiButtonSecondary(c, s.tr(i18n.NavSaves))
			if savesBtn.Clicked() {
				s.savesLoaded = false
				s.Select(PageSaves)
			}
		})
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			exportBtn := uiButtonSecondary(c, s.tr(i18n.InstanceExport))
			if exportBtn.Clicked() {
				s.exportInstance()
			}
			modpackBtn := uiButtonSecondary(c, s.tr(i18n.InstanceExportModpack))
			if modpackBtn.Clicked() {
				s.exportModpack()
			}
		})
	})

	uiCard(c, s.tr(i18n.InstanceManageTitle), func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.InstancesName))
				field.Input(c, &s.InstanceSettingsDraft.NewName, field.InputProps{Variant: field.InputFilled})
			})
			rename := uiButtonSecondary(c, s.tr(i18n.InstanceRenameAction))
			if rename.Clicked() {
				s.renameInstance()
			}
			del := uiButtonSecondary(c, s.tr(i18n.InstanceDelete))
			if del.Clicked() {
				s.deleteInstance()
			}
		})
		uiDivider(c)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.InstanceCopyName))
				field.Input(c, &s.InstanceSettingsDraft.CopyName, field.InputProps{Variant: field.InputFilled,
					Placeholder: s.tr(i18n.InstanceCopyPlaceholder),
				})
			})
			copyBtn := uiButtonSecondary(c, s.tr(i18n.InstanceCopyAction))
			if copyBtn.Clicked() {
				s.copyInstance()
			}
		})
	})

	uiCard(c, s.tr(i18n.InstanceMods), func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.End).Gap(8).Children(func() {
			openDir := uiButtonSecondary(c, s.tr(i18n.InstanceModsOpenDir))
			if openDir.Clicked() {
				s.openModsDir()
			}
			check := uiButtonSecondary(c, s.tr(i18n.ModUpdateCheck))
			if check.Clicked() {
				s.checkModUpdates()
			}
			importBtn := uiButton(c, s.tr(i18n.InstanceModsImport), 28)
			if importBtn.Clicked() {
				s.importMod()
			}
		})
		uiHint(c, s.tr(i18n.InstanceModsHint))
		field.Input(c, &s.ModSearch, field.InputProps{
			Variant: field.InputFilled, Placeholder: s.tr(i18n.InstanceModsSearchPlaceholder),
		}).FillWidth()
		if s.modUpdatesLoading {
			uiHint(c, s.tr(i18n.ModUpdateChecking))
		} else if s.modUpdatesErr != "" {
			uiHint(c, s.modUpdatesErr)
		}
		if s.instanceModsLoading {
			uiHint(c, s.tr(i18n.CompSearching))
			return
		}
		if len(s.InstanceMods) == 0 {
			return
		}
		mods := s.filteredInstanceMods()
		if len(mods) == 0 {
			uiHint(c, s.tr(i18n.InstanceModsSearchEmpty))
			return
		}
		for _, mod := range mods {
			mod := mod
			row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
					if mod.Err != "" {
						ui.Text(c, mod.FileName).FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine()
						ui.Text(c, mod.Err).FontSize(12).TextColor(tk.Error).SingleLine()
						return
					}
					title, meta := s.modTitleAndMeta(mod)
					ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine()
					ui.Text(c, meta).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
				})
				if update, ok := s.modUpdateFor(mod.FileName); ok && mod.Err == "" && s.modUpdatesFor == inst.Name {
					switch {
					case update.HasUpdate:
						ui.Text(c, fmt.Sprintf(s.tr(i18n.ModUpdateAvailable), update.LatestVersion)).FontSize(10.5).TextColor(tk.Primary).SingleLine()
						if btn := uiButtonSecondary(c, s.tr(i18n.ModUpdateAction)); btn.Clicked() {
							s.updateCompMod(update)
						}
					case update.Matched:
						ui.Text(c, s.tr(i18n.ModUpdateUpToDate)).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
					default:
						ui.Text(c, s.tr(i18n.ModUpdateUnmatched)).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
					}
				}
				label := s.tr(i18n.InstanceModDisable)
				if !mod.Enabled {
					label = s.tr(i18n.InstanceModEnable)
				}
				toggle := uiButtonSecondary(c, label)
				if toggle.Clicked() {
					s.setModEnabled(mod, !mod.Enabled)
				}
				del := uiButtonSecondary(c, s.tr(i18n.InstanceModDelete))
				if del.Clicked() {
					s.deleteMod(mod)
				}
			})
			toggleLabel := s.tr(i18n.InstanceModDisable)
			if !mod.Enabled {
				toggleLabel = s.tr(i18n.InstanceModEnable)
			}
			s.attachMenu(c, row, []overlay.MenuItem{
				{Key: "toggle", Label: toggleLabel},
				{Key: "delete", Label: s.tr(i18n.InstanceModDelete), Danger: true},
			}, func(key string) {
				switch key {
				case "toggle":
					s.setModEnabled(mod, !mod.Enabled)
				case "delete":
					s.deleteMod(mod)
				}
			})
		}
	})

	s.viewInstancePacksCard(c, "resourcepacks", i18n.InstanceResourcePacks)
	s.viewInstancePacksCard(c, "shaderpacks", i18n.InstanceShaderPacks)
	s.viewInstancePacksCard(c, "schematics", i18n.InstanceSchematics)
	s.viewInstanceScreenshotsCard(c)
	s.viewInstanceMaintenanceCard(c, inst)
}

// viewInstanceScreenshotsCard 绘制截图卡片：列表、预览与删除。
func (s *State) viewInstanceScreenshotsCard(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	uiCard(c, s.tr(i18n.InstanceScreenshots), func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.End).Gap(8).Children(func() {
			openDir := uiButtonSecondary(c, s.tr(i18n.ActionOpenFolder))
			if openDir.Clicked() && s.instanceShotsDir != "" {
				s.reveal(s.instanceShotsDir)
			}
		})
		uiHint(c, s.tr(i18n.InstanceScreenshotsHint))
		if len(s.InstanceShots) == 0 {
			uiHint(c, s.tr(i18n.InstanceScreenshotsEmpty))
			return
		}
		for _, shot := range s.InstanceShots {
			shot := shot
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				view := uiButtonSecondary(c, shot.Name)
				if view.Clicked() {
					s.selectInstanceScreenshot(shot.Name)
				}
				if shot.SizeBytes > 0 {
					ui.Text(c, formatBytes(shot.SizeBytes)).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
				}
				del := uiButtonSecondary(c, s.tr(i18n.ActionDelete))
				if del.Clicked() {
					s.deleteInstanceScreenshot(shot.Name)
				}
			})
		}
		if s.ShotSelected != "" && s.shotBitmap != nil && s.shotLoading == "" {
			bm := s.shotBitmap
			ui.Box(c).Size(320, 180).Shrink(0).Radius(12).Clip().Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, tk.PrimaryFillQuaternary, 12)
				p.Image(bm, r, ui.Contain)
			})
		}
	})
}

// viewInstanceMaintenanceCard 绘制版本与维护卡片：展示当前版本并可重装/更新。
func (s *State) viewInstanceMaintenanceCard(c *ui.Context, inst InstanceView) {
	tk := lobetheme.TokensOf(c)
	uiCard(c, s.tr(i18n.InstanceMaintenance), func() {
		version := inst.GameVersion
		if version == "" {
			version = inst.VersionID
		}
		loaderLabel := inst.LoaderID
		if loaderLabel == "" {
			loaderLabel = "Vanilla"
		}
		ui.Text(c, version+" · "+loaderLabel).FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine()
		uiHint(c, s.tr(i18n.InstanceReinstallHint))
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.End).Gap(8).Children(func() {
			label := s.tr(i18n.InstanceReinstall)
			btn := uiButtonSecondary(c, label)
			if btn.Clicked() {
				s.reinstallInstance()
			}
		})
	})
}

// viewInstancePacksCard 绘制资源包或光影包卡片：导入、打开目录、列表与删除。
func (s *State) viewInstancePacksCard(c *ui.Context, kind string, titleKey i18n.Key) {
	tk := lobetheme.TokensOf(c)
	list := s.InstancePacks[kind]
	uiCard(c, s.tr(titleKey), func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.End).Gap(8).Children(func() {
			openDir := uiButtonSecondary(c, s.tr(i18n.ActionOpenFolder))
			if openDir.Clicked() && list.Dir != "" {
				s.reveal(list.Dir)
			}
			importBtn := uiButton(c, s.tr(i18n.ActionImport), 28)
			if importBtn.Clicked() {
				s.importInstancePack(kind)
			}
		})
		uiHint(c, s.tr(i18n.InstancePacksHint))
		if len(list.Packs) == 0 {
			return
		}
		for _, pk := range list.Packs {
			pk := pk
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
					ui.Text(c, pk.Name).FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine()
					if pk.SizeBytes > 0 {
						ui.Text(c, formatBytes(pk.SizeBytes)).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
					}
				})
				del := uiButtonSecondary(c, s.tr(i18n.ActionDelete))
				if del.Clicked() {
					s.deleteInstancePack(kind, pk.Name)
				}
			})
		}
	})
}
