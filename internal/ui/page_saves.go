package ui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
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
		if s.savesLoading {
			uiHint(c, s.tr(i18n.CompSearching))
			return
		}
		if len(s.Saves) == 0 {
			uiHint(c, s.tr(i18n.SavesEmpty))
			return
		}
		for _, save := range s.Saves {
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
				reveal := uiButtonSecondary(c, s.tr(i18n.ActionOpenFolder))
				if reveal.Clicked() {
					s.reveal(save.Dir)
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
				{Key: "export", Label: s.tr(i18n.SaveExport)},
				{Key: "delete", Label: s.tr(i18n.SaveDelete), Danger: true},
			}, func(key string) {
				switch key {
				case "open":
					s.reveal(save.Dir)
				case "export":
					s.exportSave(save)
				case "delete":
					s.deleteSave(save.ID)
				}
			})
		}
	})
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
