package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// viewSaves 绘制存档管理页：当前实例的存档列表与导入。
func (s *State) viewSaves(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	if s.SelectedInstance == "" {
		uiCard(c, s.tr(i18n.SavesTitle), func() {
			uiHint(c, s.tr(i18n.InstancesSelectHint))
		})
		return
	}
	s.loadSaves()
	uiCard(c, s.tr(i18n.SavesTitle)+" · "+s.SelectedInstance, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			uiHint(c, s.tr(i18n.SavesHint))
			importBtn := uiButton(c, s.tr(i18n.SaveImport), 28)
			if importBtn.Clicked() {
				s.importSave()
			}
		})
		field.Input(c, &s.SaveSearch, field.InputProps{Variant: field.InputFilled,
			Placeholder: s.tr(i18n.SavesSearchPlaceholder),
		}).FillWidth()
		if s.savesLoading {
			uiHint(c, s.tr(i18n.CompSearching))
			return
		}
		saves := s.filteredSaves()
		if len(saves) == 0 {
			uiHint(c, s.tr(i18n.SavesEmpty))
			return
		}
		for _, save := range saves {
			save := save
			row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
					ui.Text(c, save.Name).FontSize(14).FontWeight(600).TextColor(tk.Text).SingleLine()
					meta := save.VersionName
					if meta == "" {
						meta = save.ID
					}
					if save.GameMode != "" {
						meta += " · " + s.gameModeLabel(save.GameMode)
					}
					if save.LastPlayed > 0 {
						meta += " · " + s.formatShortDateTime(time.UnixMilli(save.LastPlayed))
					}
					ui.Text(c, meta).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
				})
				ui.Text(c, formatBytes(save.SizeBytes)).FontSize(12).TextColor(tk.TextTertiary)
				datapacksBtn := uiButtonSecondary(c, s.tr(i18n.SaveDatapacks))
				if datapacksBtn.Clicked() {
					s.toggleSaveDatapacks(save)
				}
				renameBtn := uiButtonSecondary(c, s.tr(i18n.SaveRenameAction))
				if renameBtn.Clicked() {
					s.beginSaveEdit(save, "rename")
				}
				copyBtn := uiButtonSecondary(c, s.tr(i18n.SaveCopyAction))
				if copyBtn.Clicked() {
					s.beginSaveEdit(save, "copy")
				}
				exportBtn := uiButtonSecondary(c, s.tr(i18n.SaveExport))
				if exportBtn.Clicked() {
					s.exportSave(save)
				}
				deleteBtn := uiButtonSecondary(c, s.tr(i18n.SaveDelete))
				if deleteBtn.Clicked() {
					s.deleteSave(save.ID)
				}
			})
			s.attachMenu(c, row, []overlay.MenuItem{
				{Key: "open", Label: s.tr(i18n.ActionOpenFolder)},
				{Key: "rename", Label: s.tr(i18n.SaveRenameAction)},
				{Key: "copy", Label: s.tr(i18n.SaveCopyAction)},
				{Key: "datapacks", Label: s.tr(i18n.SaveDatapacks)},
				{Key: "export", Label: s.tr(i18n.SaveExport)},
				{Key: "delete", Label: s.tr(i18n.SaveDelete), Danger: true},
			}, func(key string) {
				switch key {
				case "open":
					s.reveal(save.Dir)
				case "rename":
					s.beginSaveEdit(save, "rename")
				case "copy":
					s.beginSaveEdit(save, "copy")
				case "datapacks":
					s.toggleSaveDatapacks(save)
				case "export":
					s.exportSave(save)
				case "delete":
					s.deleteSave(save.ID)
				}
			})
			if s.SaveEditingID == save.ID {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
					ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
						field.Input(c, &s.SaveEditName, field.InputProps{Variant: field.InputFilled,
							Placeholder: s.tr(i18n.SaveNewNamePlaceholder),
						}).FillWidth()
					})
					if ok := uiButton(c, s.tr(i18n.ActionSave), 32); ok.Clicked() {
						s.commitSaveEdit(save.ID)
					}
					if cancel := uiButtonSecondary(c, s.tr(i18n.ActionCancel)); cancel.Clicked() {
						s.cancelSaveEdit()
					}
				})
			}
			if s.SaveDatapacksFor == save.ID {
				ui.Column(c).FillWidth().Gap(4).Padding(6, 2, 2, 2).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						label := s.tr(i18n.SaveDatapacks)
						if s.saveDatapacksLoad {
							label += " …"
						}
						ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(tk.TextSecondary).SingleLine()
						importBtn := uiButtonSecondary(c, s.tr(i18n.SaveDatapackImport))
						if importBtn.Clicked() {
							s.importSaveDatapack(save.ID)
						}
					})
					if len(s.SaveDatapacks) == 0 && !s.saveDatapacksLoad {
						uiHint(c, s.tr(i18n.SaveDatapackEmpty))
					}
					for _, dp := range s.SaveDatapacks {
						dp := dp
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Text(c, dp.Name).FontSize(12).TextColor(tk.Text).SingleLine()
							if dp.IsDir {
								ui.Text(c, "·").FontSize(12).TextColor(tk.TextTertiary)
							}
							ui.Text(c, formatBytes(dp.SizeBytes)).FontSize(11.5).TextColor(tk.TextTertiary)
							del := uiButtonSecondary(c, s.tr(i18n.SaveDatapackDelete))
							if del.Clicked() {
								s.deleteSaveDatapack(save.ID, dp.Name)
							}
						})
					}
				})
			}
		}
	})
}

// filteredSaves 按搜索关键字过滤存档列表（名称、目录名与版本名）。
func (s *State) filteredSaves() []SaveView {
	q := strings.ToLower(strings.TrimSpace(s.SaveSearch))
	if q == "" {
		return s.Saves
	}
	out := make([]SaveView, 0, len(s.Saves))
	for _, sv := range s.Saves {
		if strings.Contains(strings.ToLower(sv.Name), q) ||
			strings.Contains(strings.ToLower(sv.ID), q) ||
			strings.Contains(strings.ToLower(sv.VersionName), q) {
			out = append(out, sv)
		}
	}
	return out
}

// gameModeLabel 把存档游戏模式标识转成界面文案。
func (s *State) gameModeLabel(mode string) string {
	switch mode {
	case "creative":
		return s.tr(i18n.SaveModeCreative)
	case "adventure":
		return s.tr(i18n.SaveModeAdventure)
	case "spectator":
		return s.tr(i18n.SaveModeSpectator)
	default:
		return s.tr(i18n.SaveModeSurvival)
	}
}

// formatBytes 把字节数格式化为人类可读大小。
func formatBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	const unit = 1024
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
