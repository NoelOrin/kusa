package ui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/choice"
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
}

// instanceListRow 绘制一行实例：左侧为选择区（含收藏标记、版本/加载器/分组信息、运行中标签与右键菜单），
// 右侧为快捷启动/停止按钮。
func (s *State) instanceListRow(c *ui.Context, inst InstanceView, active bool, onSelect func()) {
	tk := lobetheme.TokensOf(c)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
		b := ui.ButtonBase(c).Row().Grow(1).Basis(0).Padding(7, 10, 7, 10).Radius(12).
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
				ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
					ui.Text(c, inst.Name).FontSize(12.5).FontWeight(weight).TextColor(tk.Text).SingleLine()
					if inst.Favorite {
						ui.Text(c, "★").FontSize(11).TextColor(tk.Primary).SingleLine()
					}
				})
				desc := instanceVersionLine(inst)
				if inst.ModCount > 0 {
					desc += " · " + fmt.Sprintf(s.tr(i18n.InstancesModCountShort), inst.ModCount)
				}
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
		mark := func(on bool) string {
			if on {
				return "✓"
			}
			return ""
		}
		favLabel, hideLabel := s.tr(i18n.InstancesFavorite), s.tr(i18n.InstancesHide)
		if inst.Favorite {
			favLabel = s.tr(i18n.InstancesUnfavorite)
		}
		if inst.Hidden {
			hideLabel = s.tr(i18n.InstancesUnhide)
		}
		menu := []overlay.MenuItem{
			{Key: "select", Label: s.tr(i18n.ActionSelect)},
			{Key: "launch", Label: s.tr(i18n.ActionLaunch)},
			{Key: "fav", Label: favLabel},
			{Key: "settings", Label: s.tr(i18n.ActionInstanceSettings)},
			{Key: "open", Label: s.tr(i18n.ActionOpenFolder)},
			{Divider: true},
			{Key: "cat:", Label: s.tr(i18n.InstancesRemoveCategory), Extra: mark(inst.Group == "")},
		}
		for _, cat := range s.InstanceCategories {
			menu = append(menu, overlay.MenuItem{
				Key: "cat:" + cat, Label: s.tr(i18n.InstancesGroup) + ": " + cat, Extra: mark(inst.Group == cat),
			})
		}
		menu = append(menu,
			overlay.MenuItem{Key: "hide", Label: hideLabel},
			overlay.MenuItem{Divider: true},
			overlay.MenuItem{Key: "copy", Label: s.tr(i18n.InstanceCopyAction)},
			overlay.MenuItem{Key: "export", Label: s.tr(i18n.ActionExport)},
			overlay.MenuItem{Key: "trash", Label: s.tr(i18n.InstanceDelete), Danger: true},
		)
		s.attachMenu(c, b, menu, func(key string) {
			if onSelect != nil {
				onSelect()
			}
			switch {
			case key == "launch":
				s.launchInstance(inst.Name)
			case key == "fav":
				s.invoke(func(ctx context.Context) error {
					if s.Commands.ToggleInstanceFavorite == nil {
						return errActionUnavailable
					}
					return s.Commands.ToggleInstanceFavorite(ctx, inst.Name)
				})
			case key == "hide":
				s.invoke(func(ctx context.Context) error {
					if s.Commands.SetInstanceHidden == nil {
						return errActionUnavailable
					}
					return s.Commands.SetInstanceHidden(ctx, inst.Name, !inst.Hidden)
				})
			case strings.HasPrefix(key, "cat:"):
				catName := strings.TrimPrefix(key, "cat:")
				s.invoke(func(ctx context.Context) error {
					if s.Commands.SetInstanceCategory == nil {
						return errActionUnavailable
					}
					return s.Commands.SetInstanceCategory(ctx, inst.Name, catName)
				})
			case key == "settings":
				s.Select(PageInstanceSettings)
			case key == "open":
				s.openInstanceDir()
			case key == "copy":
				s.copyInstanceByName(inst.Name)
			case key == "export":
				s.exportInstanceByName(inst.Name)
			case key == "trash":
				s.deleteInstanceByName(inst.Name, false)
			}
		})
		if b.Clicked() && onSelect != nil {
			onSelect()
		}
		// 快捷启动/停止：不用进概览或右键菜单即可操作该实例。
		if inst.Running {
			stop := uiButtonSecondary(c, s.tr(i18n.InstancesQuickStop))
			if stop.Clicked() {
				s.endSession(inst.Name, false)
			}
		} else {
			launch := uiButtonSecondary(c, s.tr(i18n.InstancesQuickLaunch))
			if launch.Clicked() {
				if onSelect != nil {
					onSelect()
				}
				s.launchInstance(inst.Name)
			}
		}
	})
}

// viewInstances 绘制实例选择页右侧：多实例分组列表、当前实例概览与新建实例。
func (s *State) viewInstances(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	s.ensureMinecraftVersions()

	uiCard(c, s.tr(i18n.NavInstances), func() {
		if len(s.InstanceProblems) > 0 {
			uiHint(c, s.tr(i18n.InstancesProblemsHint))
			for _, problem := range s.InstanceProblems {
				uiHint(c, problem)
			}
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Children(func() {
				field.Input(c, &s.InstanceSearch, field.InputProps{
					Variant: field.InputFilled, Placeholder: s.tr(i18n.InstancesSearchPlaceholder),
				}).FillWidth()
			})
			refresh := uiButtonSecondary(c, s.tr(i18n.InstancesRefresh))
			if refresh.Clicked() {
				s.refreshInstancesFromCommand()
			}
		})

		sortBy := s.InstanceSortBy
		if sortBy == "" {
			sortBy = "default"
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Children(func() {
				field.Select(c, &sortBy, field.SelectProps{
					Variant: field.InputFilled,
					Options: []field.SelectOption{
						{Value: "default", Label: s.tr(i18n.InstancesSortDefault)},
						{Value: "name", Label: s.tr(i18n.InstancesSortName)},
						{Value: "count", Label: s.tr(i18n.InstancesSortCount)},
					},
				})
			})
			s.InstanceSortBy = sortBy
			dirLabel := s.tr(i18n.InstancesSortAsc)
			if s.InstanceSortDesc {
				dirLabel = s.tr(i18n.InstancesSortDesc)
			}
			if dirBtn := uiButtonSecondary(c, dirLabel); dirBtn.Clicked() {
				s.InstanceSortDesc = !s.InstanceSortDesc
			}
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
			choice.Switch(c, &s.InstanceHideEmpty, choice.SwitchProps{})
			uiLabel(c, s.tr(i18n.InstancesHideEmpty))
			choice.Switch(c, &s.InstanceShowHidden, choice.SwitchProps{})
			uiLabel(c, s.tr(i18n.InstancesShowHidden))
		})

		if !s.InstanceShowHidden {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Children(func() {
					field.Input(c, &s.NewInstanceCategory, field.InputProps{
						Variant: field.InputFilled, Placeholder: s.tr(i18n.InstancesNewCategoryPlaceholder),
					}).FillWidth()
				})
				if btn := uiButton(c, s.tr(i18n.ActionCreateCategory), 32); btn.Clicked() {
					name := strings.TrimSpace(s.NewInstanceCategory)
					if name != "" && s.invoke(func(ctx context.Context) error {
						if s.Commands.CreateInstanceCategory == nil {
							return errActionUnavailable
						}
						return s.Commands.CreateInstanceCategory(ctx, name)
					}) {
						s.NewInstanceCategory = ""
					}
				}
			})
		}

		uiDivider(c)
		groups := buildInstanceGroups(s.Instances, s.InstanceCategories, instanceGroupOptions{
			Search:     s.InstanceSearch,
			SortBy:     sortBy,
			SortDesc:   s.InstanceSortDesc,
			HideEmpty:  s.InstanceHideEmpty,
			ShowHidden: s.InstanceShowHidden,
		}, instanceGroupLabels{
			Favorites: s.tr(i18n.InstancesGroupFavorites),
			Modable:   s.tr(i18n.InstancesGroupModable),
			Regular:   s.tr(i18n.InstancesGroupRegular),
			Hidden:    s.tr(i18n.InstancesGroupHidden),
		})
		if len(groups) == 0 {
			switch {
			case s.InstanceShowHidden:
				uiHint(c, s.tr(i18n.InstancesHiddenEmpty))
			case strings.TrimSpace(s.InstanceSearch) != "":
				uiHint(c, s.tr(i18n.InstancesSearchEmpty))
			default:
				uiHint(c, s.tr(i18n.InstancesEmpty))
			}
		}
		for _, g := range groups {
			g := g
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Padding(6, 2, 2, 2).Children(func() {
					title := g.Title
					if g.Kind != "favorites" {
						title = fmt.Sprintf("%s (%d)", g.Title, len(g.Items))
					}
					ui.Text(c, title).FontSize(11).FontWeight(600).TextColor(tk.TextSecondary).SingleLine()
					if g.Kind == "custom" {
						ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
							if rb := uiLinkButton(c, s.tr(i18n.InstanceRenameAction)); rb.Clicked() {
								s.RenamingCategory = g.CategoryName
								s.RenamingCategoryName = g.CategoryName
							}
							if db := uiLinkButton(c, s.tr(i18n.ActionDelete)); db.Clicked() {
								name := g.CategoryName
								s.invoke(func(ctx context.Context) error {
									if s.Commands.DeleteInstanceCategory == nil {
										return errActionUnavailable
									}
									return s.Commands.DeleteInstanceCategory(ctx, name)
								})
							}
						})
					}
				})
				if s.RenamingCategory != "" && s.RenamingCategory == g.CategoryName {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Column(c).Grow(1).Basis(0).Children(func() {
							field.Input(c, &s.RenamingCategoryName, field.InputProps{Variant: field.InputFilled}).FillWidth()
						})
						if save := uiButton(c, s.tr(i18n.ActionSave), 28); save.Clicked() {
							to := strings.TrimSpace(s.RenamingCategoryName)
							from := s.RenamingCategory
							if to != "" && s.invoke(func(ctx context.Context) error {
								if s.Commands.RenameInstanceCategory == nil {
									return errActionUnavailable
								}
								return s.Commands.RenameInstanceCategory(ctx, from, to)
							}) {
								s.RenamingCategory = ""
								s.RenamingCategoryName = ""
							}
						}
						if cancel := uiLinkButton(c, s.tr(i18n.ActionCancel)); cancel.Clicked() {
							s.RenamingCategory = ""
							s.RenamingCategoryName = ""
						}
					})
				}
				for _, inst := range g.Items {
					inst := inst
					s.instanceListRow(c, inst, s.SelectedInstance == inst.Name, func() {
						s.SelectedInstance = inst.Name
					})
				}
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
				uiValue(c, instanceVersionLine(inst))
			})
			if inst.Running {
				ui.Text(c, s.tr(i18n.LabelRunning)).FontSize(10.5).FontWeight(500).TextColor(tk.TextTertiary)
			}
		})
		uiDivider(c)
		ver := inst.GameVersion
		if ver == "" {
			ver = inst.VersionID
		}
		s.detailRow(c, i18n.InstancesVersion, ver)
		s.detailRow(c, i18n.InstancesLoader, loaderDisplayName(inst.LoaderID))
		s.detailRow(c, i18n.InstancesModCountLabel, fmt.Sprintf(s.tr(i18n.InstancesModCountValue), inst.ModCount))
		isolated := s.tr(i18n.InstancesIsolatedOff)
		if inst.Isolated {
			isolated = s.tr(i18n.InstancesIsolatedOn)
		}
		s.detailRow(c, i18n.InstanceIsolated, isolated)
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
		if s.Commands.InstanceRoot != nil {
			uiValue(c, s.Commands.InstanceRoot())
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
		if s.Commands.InstanceRoot != nil {
			root := s.Commands.InstanceRoot()
			if root != "" {
				shown := root
				if name := strings.TrimSpace(s.NewInstance.Name); name != "" {
					shown = filepath.Join(root, name)
				}
				ui.Column(c).FillWidth().Gap(2).Children(func() {
					uiLabel(c, s.tr(i18n.DownloadInstanceLocation))
					uiValue(c, shown)
				})
			}
		}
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
