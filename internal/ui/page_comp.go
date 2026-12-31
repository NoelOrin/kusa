package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/secrets"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// instanceLabel 返回当前选中实例名或未选择提示。
func (s *State) instanceLabel() string {
	if s.SelectedInstance == "" {
		return s.tr(i18n.SetupNoInstance)
	}
	return s.SelectedInstance
}

// viewCommunityPage 绘制社区资源页面：详情优先，否则整合包导入 + 检索列表。
func (s *State) viewCommunityPage(c *ui.Context) {
	if s.CompDetailSource != "" && s.CompDetailID != "" {
		s.viewCompDetail(c)
		return
	}
	if s.Page == PageDownloadModpack {
		s.viewModpackCard(c)
	}
	s.viewCompSearch(c)
}

// compTagOptions 返回当前资源类型的分类标签选项。
func (s *State) compTagOptions(projectType string) []field.SelectOption {
	options := []field.SelectOption{{Value: "", Label: s.tr(i18n.CompAll)}}
	for _, id := range compTagOrder[projectType] {
		def, ok := compTagDefs[id]
		if !ok {
			continue
		}
		options = append(options, field.SelectOption{Value: def.id, Label: s.tr(def.label)})
	}
	return options
}

// viewCompSearch 绘制社区资源检索与结果列表；点击项目行进入详情页。
func (s *State) viewCompSearch(c *ui.Context) {
	projectType, supported := compProjectType(s.Page)
	if !supported {
		uiCard(c, s.tr(LabelKey(s.Page)), func() {
			uiHint(c, s.tr(i18n.CompUnsupportedType))
		})
		return
	}
	uiCard(c, s.tr(i18n.CompSearchTitle), func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				field.Input(c, &s.CompSearch, field.InputProps{Variant: field.InputFilled,
					Placeholder: s.tr(i18n.CompSearchPlaceholder),
				})
			})
			search := uiButton(c, s.tr(i18n.CompSearchAction), 32)
			if search.Clicked() && !s.CompSearching {
				s.CompPage = 1
				s.searchComp()
			}
		})
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.CompSource))
				field.Select(c, &s.CompSource, field.SelectProps{Variant: field.InputFilled,
					Options: []field.SelectOption{
						{Value: "modrinth", Label: "Modrinth"},
						{Value: "curseforge", Label: "CurseForge"},
					},
				})
			})
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.CompTag))
				field.Select(c, &s.CompTag, field.SelectProps{Variant: field.InputFilled, Options: s.compTagOptions(projectType)})
			})
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.CompSort))
				field.Select(c, &s.CompSort, field.SelectProps{
					Variant: field.InputFilled, Placeholder: s.tr(i18n.CompSortRelevance),
					Options: []field.SelectOption{
						{Value: "relevance", Label: s.tr(i18n.CompSortRelevance)},
						{Value: "downloads", Label: s.tr(i18n.CompSortDownloads)},
						{Value: "updated", Label: s.tr(i18n.CompSortUpdated)},
						{Value: "newest", Label: s.tr(i18n.CompSortNewest)},
					},
				})
			})
			if reset := uiTitleButton(c, lucide.RotateCcw(), 30); reset.Clicked() {
				s.CompSearch = ""
				s.CompVersion = ""
				s.CompLoader = ""
				s.CompTag = ""
				s.CompSort = "relevance"
				s.CompPage = 1
				s.searchComp()
			}
		})
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.DownloadVersion))
				field.Input(c, &s.CompVersion, field.InputProps{Variant: field.InputFilled, Placeholder: s.tr(i18n.DownloadVersionPlaceholder)})
			})
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.DownloadLoader))
				loaderOptions := []field.SelectOption{{Value: "", Label: s.tr(i18n.CompAll)}}
				for _, id := range []string{"fabric", "forge", "neoforge", "quilt", "iris", "optifine"} {
					loaderOptions = append(loaderOptions, field.SelectOption{Value: id, Label: id})
				}
				field.Select(c, &s.CompLoader, field.SelectProps{Variant: field.InputFilled, Options: loaderOptions})
			})
		})
		if s.Page == PageDownloadWorld {
			uiHint(c, s.tr(i18n.CompWorldFallback))
		}
		if s.CompSource == "curseforge" && secrets.CurseForgeAPIKeyValue() == "" {
			uiHint(c, s.tr(i18n.CompCurseForgeUnavailable))
		}
		if s.CompSearching {
			uiHint(c, s.tr(i18n.CompSearching))
		}
	})

	if s.CompResultsPage != s.Page {
		return
	}
	uiCard(c, s.tr(i18n.CompResults), func() {
		if len(s.CompResults) == 0 {
			uiHint(c, s.tr(i18n.CompSearchEmpty))
			return
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			uiHint(c, fmt.Sprintf(s.tr(i18n.CompResultsTotal), s.CompTotal))
			uiHint(c, s.tr(i18n.CompTargetHint)+" "+s.instanceLabel())
		})
		for _, p := range s.CompResults {
			p := p
			s.compProjectRow(c, p)
		}
		if s.CompTotal > compPageSize || s.CompPage > 1 {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				if s.CompPage > 1 {
					prev := uiButtonSecondary(c, s.tr(i18n.CompPagePrev))
					if prev.Clicked() {
						s.compPrevPage()
					}
				}
				uiHint(c, fmt.Sprintf(s.tr(i18n.CompPageInfo), s.CompPage, s.compTotalPages()))
				if s.CompPage < s.compTotalPages() {
					next := uiButtonSecondary(c, s.tr(i18n.CompPageNext))
					if next.Clicked() {
						s.compNextPage()
					}
				}
			})
		}
	})
}

// compProjectRow 绘制资源行：图标、标题/简介/标签/统计，点击进入详情，右侧收藏按钮。
func (s *State) compProjectRow(c *ui.Context, p CompProjectView) {
	tk := lobetheme.TokensOf(c)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Children(func() {
		row := ui.ButtonBase(c).Row().Grow(1).Basis(0).AlignItems(ui.Center).Gap(10).Padding(7, 9).Radius(12).Background(tk.FillTertiary).Cursor(ui.CursorPointer).Transition(motion.Fade)
		if row.Hovered() {
			row = row.Background(tk.FillSecondary)
		}
		row.Children(func() {
			uiAvatar(c, p.Title, 34)
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				ui.Text(c, p.Title).FontSize(13.5).FontWeight(600).TextColor(tk.Text).SingleLine()
				if p.Summary != "" {
					ui.Text(c, p.Summary).FontSize(10.5).TextColor(tk.TextSecondary).SingleLine()
				}
				meta := p.Source
				if len(p.Categories) > 0 {
					meta += " · " + strings.Join(p.Categories, ", ")
				}
				meta += fmt.Sprintf(" · %s %d", s.tr(i18n.CompDownloads), p.Downloads)
				if p.UpdatedAt > 0 {
					meta += " · " + fmt.Sprintf(s.tr(i18n.CompDetailUpdated), formatCompDate(p.UpdatedAt))
				}
				ui.Text(c, meta).FontSize(10).TextColor(tk.TextTertiary).SingleLine()
			})
		})
		if row.Clicked() {
			s.openCompDetail(p.Source, p.ID)
		}
		favIcon := lucide.Heart()
		if fav := uiTitleButton(c, favIcon, 28); fav.Clicked() {
			s.toggleCompFavorite(p, !p.Favorite)
		}
	})
}

// formatCompDate 把 Unix 秒格式化为本地日期。
func formatCompDate(seconds int64) string {
	return time.Unix(seconds, 0).Local().Format("2006-01-02")
}

// viewCompDetail 绘制资源详情页：顶部简介/操作、实例兼容筛选与文件列表。
func (s *State) viewCompDetail(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	projectType := s.CompDetail.ProjectType
	if projectType == "" {
		if typ, ok := compProjectType(s.Page); ok {
			projectType = typ
		}
	}
	if projectType == "" {
		s.closeCompDetail()
		return
	}
	p := s.CompDetail
	uiCard(c, "", func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			if back := uiTitleButton(c, lucide.ArrowLeft(), 30); back.Clicked() {
				s.closeCompDetail()
				return
			}
			uiAvatar(c, p.Title, 36)
			ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
				ui.Text(c, p.Title).FontSize(15).FontWeight(600).TextColor(tk.Text).SingleLine()
				ui.Text(c, p.Source+" · "+p.ID).FontSize(10).TextColor(tk.TextTertiary).SingleLine()
			})
			if fav := uiTitleButton(c, lucide.Heart(), 30); fav.Clicked() {
				s.toggleCompFavorite(p, !p.Favorite)
				if s.LastError == "" {
					s.CompDetail.Favorite = !p.Favorite
				}
			}
		})
		if s.CompDetailLoading {
			uiHint(c, s.tr(i18n.CompSearching))
			return
		}
		if s.CompDetailErr != "" {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				uiHint(c, s.CompDetailErr)
				if retry := uiLinkButton(c, s.tr(i18n.ActionRetry)); retry.Clicked() {
					s.openCompDetail(s.CompDetailSource, s.CompDetailID)
				}
			})
			return
		}
		if p.Summary != "" {
			uiValue(c, p.Summary)
		}
		meta := ""
		if len(p.Categories) > 0 {
			meta = strings.Join(p.Categories, ", ")
		}
		if meta != "" {
			meta += " · "
		}
		meta += fmt.Sprintf(s.tr(i18n.CompDetailDownloads), p.Downloads)
		if p.UpdatedAt > 0 {
			meta += " · " + fmt.Sprintf(s.tr(i18n.CompDetailUpdated), formatCompDate(p.UpdatedAt))
		}
		uiHint(c, meta)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			website := uiButtonSecondary(c, s.tr(i18n.CompOpenWebsite))
			if website.Clicked() {
				s.openCompProjectPage(p, projectType)
			}
		})
	})

	uiCard(c, s.tr(i18n.CompFilesTitle), func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.CompDetailVersion))
				options := []field.SelectOption{{Value: "", Label: s.tr(i18n.CompAll)}}
				for _, v := range s.compDetailVersions() {
					options = append(options, field.SelectOption{Value: v, Label: v})
				}
				field.Select(c, &s.CompDetailVersionFilter, field.SelectProps{Variant: field.InputFilled, Options: options})
			})
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.CompDetailLoader))
				options := []field.SelectOption{{Value: "", Label: s.tr(i18n.CompAll)}}
				for _, l := range s.compDetailLoaders() {
					options = append(options, field.SelectOption{Value: l, Label: l})
				}
				field.Select(c, &s.CompDetailLoaderFilter, field.SelectProps{Variant: field.InputFilled, Options: options})
			})
		})
		uiHint(c, s.tr(i18n.CompTargetHint)+" "+s.instanceLabel())
		if projectType == "datapack" {
			if s.compTargetWorldFor != s.SelectedInstance {
				s.CompTargetWorld = ""
				s.compTargetWorldFor = s.SelectedInstance
			}
			s.loadSaves()
			options := make([]field.SelectOption, 0, len(s.Saves))
			for _, sv := range s.Saves {
				options = append(options, field.SelectOption{Value: sv.ID, Label: sv.Name})
			}
			uiLabel(c, s.tr(i18n.CompDataPackTargetWorld))
			field.Select(c, &s.CompTargetWorld, field.SelectProps{Variant: field.InputFilled, Options: options})
			uiHint(c, s.tr(i18n.CompDataPackTargetHint))
		}
		if s.CompFilesLoading {
			uiHint(c, s.tr(i18n.CompSearching))
			return
		}
		files := s.compDetailFilteredFiles()
		if len(files) == 0 {
			uiHint(c, s.tr(i18n.CompDetailNoFiles))
			return
		}
		for _, f := range files {
			f := f
			ui.Column(c).FillWidth().Padding(7, 9).Radius(12).Background(tk.FillTertiary).Gap(3).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
						ui.Text(c, f.Name).FontSize(12.5).FontWeight(600).TextColor(tk.Text).SingleLine()
						meta := f.Version
						if f.ReleaseType != "" {
							meta += " · " + f.ReleaseType
						}
						if len(f.GameVersions) > 0 {
							meta += " · " + strings.Join(f.GameVersions, ", ")
						}
						if len(f.Loaders) > 0 {
							meta += " · " + strings.Join(f.Loaders, ", ")
						}
						ui.Text(c, meta).FontSize(10).TextColor(tk.TextTertiary).SingleLine()
						info := formatBytes(f.Size)
						if f.PublishedAt > 0 {
							info += " · " + formatCompDate(f.PublishedAt)
						}
						ui.Text(c, info).FontSize(10).TextColor(tk.TextTertiary).SingleLine()
					})
					btnLabel := s.tr(i18n.CompDetailInstall)
					if projectType == "modpack" {
						btnLabel = s.tr(i18n.ActionImport)
					}
					install := uiButton(c, btnLabel, 28)
					if install.Clicked() {
						s.installComp(f, projectType)
					}
					save := uiButtonSecondary(c, s.tr(i18n.CompDetailSave))
					if save.Clicked() {
						s.saveCompFile(f, projectType)
					}
				})
			})
		}
	})
}

// viewCompFavorites 绘制收藏夹：分组标签、新建/重命名/删除、分组内资源与移动。
func (s *State) viewCompFavorites(c *ui.Context) {
	if !s.compFavoritesLoaded && !s.compFavoritesLoading && s.Commands.CompFavorites != nil {
		s.loadCompFavorites()
	}
	s.loadCompFavoriteGroups()
	if len(s.CompFavorites) != len(s.CompFavoriteMoveTargets) {
		targets := make([]string, len(s.CompFavorites))
		for i := range s.CompFavorites {
			targets[i] = s.CompFavorites[i].Group
		}
		s.CompFavoriteMoveTargets = targets
	}
	for i := range s.CompFavorites {
		if i < len(s.CompFavoriteMoveTargets) && s.CompFavoriteMoveTargets[i] != s.CompFavorites[i].Group {
			s.moveCompFavorite(i)
		}
	}
	uiCard(c, s.tr(i18n.NavDownloadFavorites), func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			groups := append([]string{""}, s.CompFavoriteGroups...)
			for _, group := range groups {
				label := s.tr(i18n.CompFavoriteDefaultGroup)
				if group != "" {
					label = group
				}
				if group == s.CompFavoriteGroup {
					if btn := uiButton(c, label, 28); btn.Clicked() {
						s.CompFavoriteGroup = group
					}
				} else {
					if btn := uiButtonSecondary(c, label); btn.Clicked() {
						s.CompFavoriteGroup = group
					}
				}
			}
		})
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.CompFavoriteNewGroup))
				field.Input(c, &s.CompFavoriteDraft, field.InputProps{Variant: field.InputFilled, Placeholder: s.tr(i18n.CompFavoriteGroupPlaceholder)})
			})
			if btn := uiButtonSecondary(c, s.tr(i18n.CompFavoriteCreate)); btn.Clicked() {
				s.createCompFavoriteGroup()
			}
		})
		if s.CompFavoriteGroup != "" {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
					uiLabel(c, s.tr(i18n.CompFavoriteNewName))
					field.Input(c, &s.CompFavoriteRenameDraft, field.InputProps{Variant: field.InputFilled, Placeholder: s.CompFavoriteGroup})
				})
				if btn := uiButtonSecondary(c, s.tr(i18n.CompFavoriteRename)); btn.Clicked() {
					s.renameCompFavoriteGroup()
				}
				if btn := uiButtonSecondary(c, s.tr(i18n.CompFavoriteDelete)); btn.Clicked() {
					s.deleteCompFavoriteGroup()
				}
			})
		}
		if s.compFavoritesLoading {
			uiHint(c, s.tr(i18n.CompSearching))
			return
		}
		if len(s.CompFavorites) == 0 {
			uiHint(c, s.tr(i18n.DownloadFavoritesEmpty))
			uiHint(c, s.tr(i18n.DownloadFavoritesHint))
			return
		}
		shown := 0
		for i, p := range s.CompFavorites {
			if p.Group != s.CompFavoriteGroup {
				continue
			}
			shown++
			p := p
			idx := i
			s.compProjectRow(c, p)
			ui.Row(c).FillWidth().AlignItems(ui.End).Gap(8).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
					uiLabel(c, s.tr(i18n.CompFavoriteMoveTo))
					field.Select(c, &s.CompFavoriteMoveTargets[idx], field.SelectProps{Variant: field.InputFilled, Options: s.favoriteGroupOptions()})
				})
			})
		}
		if shown == 0 {
			uiHint(c, s.tr(i18n.DownloadFavoritesEmpty))
		}
	})
}

// viewModpackCard 绘制整合包导入卡片：本地路径、选择文件、导入与支持格式说明。
func (s *State) viewModpackCard(c *ui.Context) {
	uiCard(c, s.tr(i18n.DownloadModpackTitle), func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.DownloadModpack))
				field.Input(c, &s.Download.ModpackPath, field.InputProps{Variant: field.InputFilled,
					Placeholder: s.tr(i18n.DownloadModpackPlaceholder),
				})
			})
			choose := uiButtonSecondary(c, s.tr(i18n.ActionChooseFile))
			if choose.Clicked() {
				s.chooseModpackFile()
			}
			importBtn := uiButton(c, s.tr(i18n.ActionImport), 32)
			if importBtn.Clicked() {
				s.importModpack()
			}
		})
		uiHint(c, s.tr(i18n.DownloadModpackHint))
		uiHint(c, s.tr(i18n.DownloadModpackFormats))
	})
}
