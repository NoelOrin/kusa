package ui

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// InstanceDraft 是实例页的新建草稿。
type InstanceDraft struct {
	// Name 是实例名。
	Name string
	// VersionID 是游戏版本。
	VersionID string
	// Location 是实例父文件夹；空表示默认实例根目录。
	Location string
}

// instanceListRow 绘制一行实例：圆角浅底行、主题色头像与运行中胶囊标签，返回是否被点击。
func (s *State) instanceListRow(c *ui.Context, inst InstanceView, active bool, onSelect func()) bool {
	tk := lobetheme.TokensOf(c)
	b := ui.ButtonBase(c).Row().FillWidth().Padding(7, 10, 7, 10).Radius(12).
		Background(tk.FillTertiary).AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer).
		Transition(motion.Fade)
	switch {
	case active:
		b = b.Background(tk.FillSecondary)
	case b.Hovered():
		b = b.Background(tk.FillSecondary)
	}
	weight := 500
	if active {
		weight = 600
	}
	if active {
		b = b.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X + 1, Y: r.Y + 9, W: 3, H: r.H - 18}, tk.Primary, 1.5)
		})
	}
	b.Children(func() {
		uiAvatar(c, inst.Name, 30)
		ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
			ui.Text(c, inst.Name).FontSize(12.5).FontWeight(weight).TextColor(tk.Text).SingleLine()
			desc := inst.VersionID
			if inst.Group != "" {
				desc += " · " + s.tr(i18n.InstancesGroup) + ": " + inst.Group
			}
			if inst.CustomInfo != "" {
				desc += " · " + inst.CustomInfo
			}
			ui.Text(c, desc).FontSize(10).TextColor(tk.TextTertiary).SingleLine()
		})
		if inst.Running {
			ui.Row(c).Background(tk.PrimaryFillTertiary).Radius(999).Padding(4, 9, 4, 9).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(4, 4).Radius(2).Background(tk.Primary).Shrink(0)
				ui.Text(c, s.tr(i18n.LabelRunning)).FontSize(9).FontWeight(600).
					TextColor(tk.PrimaryText).SingleLine()
			})
		}
	})
	s.attachMenu(c, b, []overlay.MenuItem{
		{Key: "select", Label: s.tr(i18n.ActionSelect)},
		{Key: "settings", Label: s.tr(i18n.ActionInstanceSettings)},
		{Key: "open", Label: s.tr(i18n.ActionOpenFolder)},
	}, func(key string) {
		if onSelect != nil {
			onSelect()
		}
		switch key {
		case "settings":
			s.Select(PageInstanceSettings)
		case "open":
			s.openInstanceDir()
		}
	})
	clicked := b.Clicked()
	if clicked && onSelect != nil {
		onSelect()
	}
	return clicked
}

// viewInstances 绘制实例选择页右侧：当前实例概览与新建实例。
func (s *State) viewInstances(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	s.ensureMinecraftVersions()

	uiCard(c, s.tr(i18n.NavInstances), func() {
		if len(s.Instances) == 0 {
			uiHint(c, s.tr(i18n.InstancesEmpty))
			return
		}
		for _, inst := range s.Instances {
			inst := inst
			s.instanceListRow(c, inst, s.SelectedInstance == inst.Name, func() {
				s.SelectedInstance = inst.Name
			})
		}
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			uiHint(c, s.tr(i18n.InstancesImportHint))
			importBtn := uiButtonSecondary(c, s.tr(i18n.InstancesImport))
			if importBtn.Clicked() {
				s.importInstance()
			}
		})
	})

	uiCard(c, s.tr(i18n.InstancesOverview), func() {
		if len(s.Instances) == 0 {
			uiHint(c, s.tr(i18n.InstancesEmpty))
			uiHint(c, s.tr(i18n.InstancesEmptyDesc))
			return
		}
		inst, ok := s.selectedInstanceView()
		if !ok {
			uiHint(c, s.tr(i18n.InstancesSelectHint))
			return
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			uiAvatar(c, inst.Name, 36)
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				ui.Text(c, inst.Name).FontSize(14).FontWeight(600).TextColor(tk.Text).SingleLine()
				uiValue(c, inst.VersionID)
			})
			if inst.Running {
				ui.Text(c, s.tr(i18n.LabelRunning)).FontSize(10.5).FontWeight(500).TextColor(tk.TextTertiary)
			}
		})
		uiDivider(c)
		s.detailRow(c, i18n.InstancesVersion, inst.VersionID)
		if inst.CustomInfo != "" {
			s.detailRow(c, i18n.SettingsCustomInfo, inst.CustomInfo)
		}
		if inst.Group != "" {
			s.detailRow(c, i18n.InstancesGroup, inst.Group)
		}
		if inst.Dir != "" {
			s.detailRow(c, i18n.InstancesDir, inst.Dir)
		}
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			launch := uiButton(c, s.tr(i18n.ActionLaunch), 32)
			if launch.Clicked() {
				s.launchSelected()
			}
			settings := uiButtonSecondary(c, s.tr(i18n.ActionInstanceSettings))
			if settings.Clicked() {
				s.Select(PageInstanceSettings)
			}
			saves := uiButtonSecondary(c, s.tr(i18n.NavSaves))
			if saves.Clicked() {
				s.savesLoaded = false
				s.Select(PageSaves)
			}
			open := uiButtonSecondary(c, s.tr(i18n.ActionOpenFolder))
			if open.Clicked() {
				s.openInstanceDir()
			}
		})
	})

	uiCard(c, s.tr(i18n.InstancesFolders), func() {
		if s.Commands.InstanceRoots != nil {
			for _, root := range s.Commands.InstanceRoots() {
				uiValue(c, root)
			}
		}
		if s.Commands.SelectFolder != nil && s.Commands.AddInstanceRoot != nil {
			if add := uiButtonSecondary(c, s.tr(i18n.ActionAddFolder)); add.Clicked() {
				s.addInstanceFolder()
			}
		}
		uiHint(c, s.tr(i18n.InstancesFoldersHint))
	})

	uiCard(c, s.tr(i18n.InstancesNew), func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.InstancesName))
				field.Input(c, &s.NewInstance.Name, field.InputProps{Variant: field.InputFilled,
					Placeholder: s.tr(i18n.InstancesNamePlaceholder),
				})
			})
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.InstancesVersion))
				s.gameVersionControl(c, &s.NewInstance.VersionID)
			})
			btn := uiButton(c, s.tr(i18n.ActionCreate), 32)
			if btn.Clicked() {
				s.createInstance()
			}
		})
		root := ""
		if s.Commands.InstanceRoot != nil {
			root = s.Commands.InstanceRoot()
		}
		location := strings.TrimSpace(s.NewInstance.Location)
		if location == "" {
			location = root
		}
		if location != "" {
			shown := location
			if name := strings.TrimSpace(s.NewInstance.Name); name != "" {
				shown = filepath.Join(location, name)
			}
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				uiLabel(c, s.tr(i18n.DownloadInstanceLocation))
				uiValue(c, shown)
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				if s.Commands.SelectFolder != nil {
					if btn := uiButtonSecondary(c, s.tr(i18n.ActionChangeLocation)); btn.Clicked() {
						s.chooseInstanceLocation(&s.NewInstance.Location)
					}
				}
				if location != root {
					if btn := uiLinkButton(c, s.tr(i18n.ActionResetLocation)); btn.Clicked() {
						s.NewInstance.Location = ""
					}
				}
			})
			uiHint(c, s.tr(i18n.DownloadInstanceLocationHint))
		}
	})
}

// addInstanceFolder 选择一个包含实例子目录的文件夹并登记，刷新实例列表。
func (s *State) addInstanceFolder() {
	if s.Commands.SelectFolder == nil || s.Commands.AddInstanceRoot == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	s.invoke(func(ctx context.Context) error {
		dir, err := s.Commands.SelectFolder(ctx)
		if err != nil {
			return err
		}
		if strings.TrimSpace(dir) == "" {
			return nil
		}
		return s.Commands.AddInstanceRoot(ctx, dir)
	})
}

// detailRow 绘制「标签 — 值」的一行概览信息。
func (s *State) detailRow(c *ui.Context, labelKey i18n.Key, value string) {
	tk := lobetheme.TokensOf(c)
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Padding(7, 0).
		BorderWidth(0, 0, 1, 0).BorderColor(tk.BorderSecondary).Children(func() {
		ui.Text(c, s.tr(labelKey)).FontSize(8).LetterSpacing(1).Font(monoFont).
			TextColor(tk.TextTertiary).Width(84).SingleLine()
		ui.Text(c, value).FontSize(11.5).TextColor(tk.Text).Grow(1).Basis(0).SingleLine()
	})
}
