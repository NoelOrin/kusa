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
	}
	s.loadInstanceMods()

	uiCard(c, s.tr(i18n.InstanceSettingsTitle), func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			uiAvatar(c, inst.Name, 40)
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				ui.Text(c, inst.Name).FontSize(15).FontWeight(600).TextColor(tk.Text).SingleLine()
				uiValue(c, inst.VersionID)
			})
			if inst.Running {
				ui.Text(c, s.tr(i18n.LabelRunning)).FontSize(12).FontWeight(600).TextColor(tk.Primary)
			}
		})
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.InstancesVersion)).SingleLine()
				field.Input(c, &s.InstanceSettingsDraft.VersionID, field.InputProps{Variant: field.InputFilled}).FillWidth()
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
			s.numberField(c, i18n.InstanceMemoryCustomMB, &s.InstanceSettingsDraft.MemoryMB, memory.MinMemoryMB, memory.MaxMemoryMB, 512)
		}
		res := s.instanceMemoryResolution(inst)
		uiValue(c, fmt.Sprintf(s.tr(i18n.InstanceMemoryEffective), res.MemoryMB))
		if res.AutoUsed {
			uiHint(c, s.autoMemoryDetail(res.Auto))
		}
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
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			save := uiButton(c, s.tr(i18n.ActionSaveSettings), 32)
			if save.Clicked() {
				s.saveInstanceSettings()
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

	uiCard(c, s.tr(i18n.InstanceRename), func() {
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
		for _, mod := range s.InstanceMods {
			mod := mod
			row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
					title, meta := s.modTitleAndMeta(mod)
					ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine()
					ui.Text(c, meta).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
				})
				if update, ok := s.modUpdateFor(mod.FileName); ok && s.modUpdatesFor == inst.Name {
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
}
