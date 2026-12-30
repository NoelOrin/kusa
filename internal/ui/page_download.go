package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// DownloadDraft 是下载页的安装与整合包草稿。
type DownloadDraft struct {
	VersionID     string
	LoaderID      string
	LoaderVersion string
	ModpackPath   string
}

// downloadLoaderID 返回安装页面固定的加载器标识；第二个返回值表示是否固定。
func downloadLoaderID(p Page) (string, bool) {
	switch p {
	case PageDownloadClient:
		return "", true
	case PageDownloadOptiFine:
		return "optifine", true
	case PageDownloadForge:
		return "forge", true
	case PageDownloadNeoForge:
		return "neoforge", true
	case PageDownloadCleanroom:
		return "cleanroom", true
	case PageDownloadFabric:
		return "fabric", true
	case PageDownloadLegacyFabric:
		return "legacyfabric", true
	case PageDownloadLabyMod:
		return "labymod", true
	case PageDownloadLiteLoader:
		return "liteloader", true
	default:
		return "", false
	}
}

// isCommunityDownloadPage 判断是否社区资源类页面。
func isCommunityDownloadPage(p Page) bool {
	switch p {
	case PageDownloadMod, PageDownloadModpack, PageDownloadDataPack,
		PageDownloadResourcePack, PageDownloadShader, PageDownloadWorld:
		return true
	default:
		return false
	}
}

// viewDownload 绘制下载标签下的所有子页。
func (s *State) viewDownload(c *ui.Context) {
	switch {
	case s.Page == PageDownloadFavorites:
		s.viewCompFavorites(c)
	case s.Page == PageDownloadModpack:
		s.viewModpackCard(c)
		s.viewCompSearch(c)
		s.viewCompFiles(c)
		s.viewProgressCards(c)
	case isCommunityDownloadPage(s.Page):
		s.viewCompSearch(c)
		s.viewCompFiles(c)
		s.viewProgressCards(c)
	default:
		s.viewInstallCard(c)
		s.viewProgressCards(c)
	}
}

// viewInstallCard 绘制游戏/加载器安装卡片。
func (s *State) viewInstallCard(c *ui.Context) {
	title := s.tr(i18n.DownloadInstallTitle)
	loaderID, fixed := downloadLoaderID(s.Page)
	if fixed {
		title = s.tr(i18n.ActionInstall) + " " + s.tr(LabelKey(s.Page))
	}
	s.ensureMinecraftVersions()
	uiCard(c, title, func() {
		s.formField(c, i18n.DownloadVersion, func() {
			s.gameVersionControl(c, &s.Download.VersionID)
		})
		if fixed {
			if loaderID != "" {
				s.ensureLoaderVersions()
				s.formField(c, i18n.DownloadLoaderVersion, func() {
					s.loaderVersionControl(c, &s.Download.LoaderVersion)
				})
			}
		} else {
			ui.Row(c).FillWidth().Gap(12).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
					uiLabel(c, s.tr(i18n.DownloadLoader))
					field.Input(c, &s.Download.LoaderID, field.InputProps{Variant: field.InputFilled,
						Placeholder: s.tr(i18n.DownloadLoaderPlaceholder),
					})
				})
				ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
					uiLabel(c, s.tr(i18n.DownloadLoaderVersion))
					s.ensureLoaderVersions()
					s.loaderVersionControl(c, &s.Download.LoaderVersion)
				})
			})
		}
		uiHint(c, s.tr(i18n.DownloadInstallHint))
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			btn := uiButton(c, s.tr(i18n.ActionInstall), 32)
			if btn.Clicked() {
				s.installVersion()
			}
		})
	})
}

// gameVersionControl 绘制游戏版本下拉与手输兜底，并显示加载/错误状态。
func (s *State) gameVersionControl(c *ui.Context, selected *string) {
	if len(s.MinecraftVersions) > 0 {
		options := make([]field.SelectOption, 0, len(s.MinecraftVersions))
		for _, v := range s.MinecraftVersions {
			label := v.ID
			if v.Type != "" {
				label += " · " + v.Type
			}
			options = append(options, field.SelectOption{Value: v.ID, Label: label})
		}
		field.Select(c, selected, field.SelectProps{
			Variant: field.InputFilled, Placeholder: s.tr(i18n.DownloadVersionPlaceholder), Options: options,
		})
	}
	field.Input(c, selected, field.InputProps{Variant: field.InputFilled,
		Placeholder: s.tr(i18n.DownloadVersionPlaceholder),
	})
	s.listStatusHint(c, s.VersionsLoading, s.VersionsErr,
		i18n.DownloadVersionsLoading, i18n.DownloadVersionsError, s.retryMinecraftVersions)
}

// loaderVersionControl 绘制加载器版本下拉与手输兜底，并显示加载/错误状态。
func (s *State) loaderVersionControl(c *ui.Context, selected *string) {
	if len(s.LoaderVersions) > 0 {
		options := make([]field.SelectOption, 0, len(s.LoaderVersions))
		for _, v := range s.LoaderVersions {
			label := v.Version
			if v.ReleaseType != "" {
				label += " · " + v.ReleaseType
			}
			options = append(options, field.SelectOption{Value: v.Version, Label: label})
		}
		field.Select(c, selected, field.SelectProps{
			Variant: field.InputFilled, Placeholder: s.tr(i18n.DownloadLoaderVersionPlaceholder), Options: options,
		})
	}
	field.Input(c, selected, field.InputProps{Variant: field.InputFilled,
		Placeholder: s.tr(i18n.DownloadLoaderVersionPlaceholder),
	})
	s.listStatusHint(c, s.LoaderVersionsLoading, s.LoaderVersionsErr,
		i18n.DownloadLoaderVersionsLoading, i18n.DownloadLoaderVersionsError, s.retryLoaderVersions)
}

// listStatusHint 显示异步列表的加载中/错误状态，错误时提供重试入口。
func (s *State) listStatusHint(c *ui.Context, loading bool, errMsg string, loadingKey, errKey i18n.Key, retry func()) {
	switch {
	case loading:
		uiHint(c, s.tr(loadingKey))
	case errMsg != "":
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			uiHint(c, fmt.Sprintf(s.tr(errKey), errMsg))
			btn := uiLinkButton(c, s.tr(i18n.ActionRetry))
			if btn.Clicked() && retry != nil {
				retry()
			}
		})
	}
}

// viewCompSearch 绘制社区资源检索卡片。
func (s *State) viewCompSearch(c *ui.Context) {
	projectType, supported := compProjectType(s.Page)
	if !supported {
		uiCard(c, s.tr(LabelKey(s.Page)), func() {
			uiHint(c, s.tr(i18n.CompUnsupportedType))
		})
		return
	}
	_ = projectType
	title := s.tr(LabelKey(s.Page)) + " · " + s.tr(i18n.CompSearchTitle)
	uiCard(c, title, func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.CompSearch))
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
		ui.Row(c).FillWidth().Gap(12).Children(func() {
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
				uiLabel(c, s.tr(i18n.DownloadVersion))
				field.Input(c, &s.CompVersion, field.InputProps{Variant: field.InputFilled, Placeholder: "1.20.4"})
			})
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.DownloadLoader))
				field.Input(c, &s.CompLoader, field.InputProps{Variant: field.InputFilled, Placeholder: "fabric"})
			})
		})
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.CompSort))
				field.Select(c, &s.CompSort, field.SelectProps{
					Variant:     field.InputFilled,
					Placeholder: s.tr(i18n.CompSortRelevance),
					Options: []field.SelectOption{
						{Value: "relevance", Label: s.tr(i18n.CompSortRelevance)},
						{Value: "downloads", Label: s.tr(i18n.CompSortDownloads)},
						{Value: "updated", Label: s.tr(i18n.CompSortUpdated)},
						{Value: "newest", Label: s.tr(i18n.CompSortNewest)},
					},
				})
			})
		})
		if s.Page == PageDownloadWorld {
			uiHint(c, s.tr(i18n.CompWorldFallback))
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
			s.compProjectRow(c, p, s.CompFilesProject == p.ID && s.CompFilesSource == p.Source, func() {
				s.loadCompFiles(p.Source, p.ID)
			})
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

// instanceLabel 返回当前选中实例名或未选择提示。
func (s *State) instanceLabel() string {
	if s.SelectedInstance == "" {
		return s.tr(i18n.SetupNoInstance)
	}
	return s.SelectedInstance
}

// compProjectRow 绘制一行资源项目：标题、摘要、下载量、收藏与查看文件。
func (s *State) compProjectRow(c *ui.Context, p CompProjectView, active bool, onFiles func()) {
	tk := lobetheme.TokensOf(c)
	ui.Column(c).FillWidth().Padding(9, 11, 9, 11).Radius(12).Gap(3).Background(tk.FillTertiary).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, p.Title).FontSize(14).FontWeight(600).TextColor(tk.Text).Grow(1).Basis(0).SingleLine()
			favLabel := s.tr(i18n.CompFavoriteAdd)
			if p.Favorite {
				favLabel = s.tr(i18n.CompFavoriteRemove)
			}
			fav := uiLinkButton(c, favLabel)
			if fav.Clicked() {
				s.toggleCompFavorite(p, !p.Favorite)
			}
			if onFiles != nil {
				filesLabel := s.tr(i18n.CompFilesAction)
				if active {
					filesLabel = s.tr(i18n.CompFilesActionActive)
				}
				files := uiLinkButton(c, filesLabel)
				if files.Clicked() {
					onFiles()
				}
			}
		})
		if p.Summary != "" {
			ui.Text(c, p.Summary).FontSize(12).TextColor(tk.TextSecondary).MaxLines(2)
		}
		ui.Text(c, fmt.Sprintf("%s · %s %d", p.Source, s.tr(i18n.CompDownloads), p.Downloads)).
			FontSize(12).TextColor(tk.TextTertiary).SingleLine()
	})
}

// viewCompFiles 绘制选中项目的文件列表与下载按钮。
func (s *State) viewCompFiles(c *ui.Context) {
	projectType, supported := compProjectType(s.Page)
	if !supported || s.CompFilesProject == "" || s.CompFilesSource == "" {
		return
	}
	if s.CompFilesLoading {
		uiCard(c, s.tr(i18n.CompFilesTitle), func() { uiHint(c, s.tr(i18n.CompSearching)) })
		return
	}
	if len(s.CompFiles) == 0 {
		uiCard(c, s.tr(i18n.CompFilesTitle), func() { uiHint(c, s.tr(i18n.CompNoFiles)) })
		return
	}
	title := s.tr(i18n.CompFilesTitle) + " · " + s.compFilesProjectTitle()
	uiCard(c, title, func() {
		uiHint(c, s.tr(i18n.CompTargetHint)+" "+s.instanceLabel())
		for _, f := range s.CompFiles {
			f := f
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
					ui.Text(c, f.Name).FontSize(13).TextColor(lobetheme.TokensOf(c).Text).SingleLine()
					meta := f.Version
					if len(f.GameVersions) > 0 {
						meta += " · " + strings.Join(f.GameVersions, ", ")
					}
					if len(f.Loaders) > 0 {
						meta += " · " + strings.Join(f.Loaders, ", ")
					}
					ui.Text(c, meta).FontSize(12).TextColor(lobetheme.TokensOf(c).TextTertiary).SingleLine()
				})
				btnLabel := s.tr(i18n.ActionDownload)
				if projectType == "modpack" {
					btnLabel = s.tr(i18n.ActionImport)
				}
				btn := uiButton(c, btnLabel, 28)
				if btn.Clicked() {
					s.installComp(f, projectType)
				}
			})
		}
	})
}

// compFilesProjectTitle 返回当前文件列表对应项目的标题。
func (s *State) compFilesProjectTitle() string {
	for _, p := range s.CompResults {
		if p.ID == s.CompFilesProject && p.Source == s.CompFilesSource {
			return p.Title
		}
	}
	if s.CompFilesProject != "" {
		return s.CompFilesProject
	}
	return ""
}

// viewCompFavorites 绘制收藏夹页面并在首次进入时加载收藏。
func (s *State) viewCompFavorites(c *ui.Context) {
	if !s.compFavoritesLoaded && !s.compFavoritesLoading && s.Commands.CompFavorites != nil {
		s.loadCompFavorites()
	}
	uiCard(c, s.tr(i18n.NavDownloadFavorites), func() {
		if s.compFavoritesLoading {
			uiHint(c, s.tr(i18n.CompSearching))
			return
		}
		if len(s.CompFavorites) == 0 {
			uiHint(c, s.tr(i18n.DownloadFavoritesEmpty))
			uiHint(c, s.tr(i18n.DownloadFavoritesHint))
			return
		}
		for _, p := range s.CompFavorites {
			p := p
			s.compProjectRow(c, p, false, nil)
		}
	})
}

// viewModpackCard 绘制整合包导入卡片。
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
	})
}

// viewProgressCards 在有任务时绘制下载与安装进度卡片。
func (s *State) viewProgressCards(c *ui.Context) {
	if s.Downloads.Name == "" && s.Installs.Name == "" {
		return
	}
	if s.Downloads.Name != "" {
		s.progressCard(c, i18n.DownloadProgress, s.Downloads)
	}
	if s.Installs.Name != "" {
		s.progressCard(c, i18n.InstallProgress, s.Installs)
	}
}

// progressCard 绘制一张进度卡片。
func (s *State) progressCard(c *ui.Context, titleKey i18n.Key, p ProgressView) {
	tk := lobetheme.TokensOf(c)
	uiCard(c, s.tr(titleKey), func() {
		text := p.Name
		if p.Step != "" {
			text += " · " + p.Step
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, text).FontSize(13).TextColor(tk.Text).SingleLine()
			ui.Text(c, fmt.Sprintf("%.0f%%", p.Percent()*100)).FontSize(12).FontWeight(600).TextColor(tk.Primary)
		})
		uiProgressBar(c, p.Percent())
	})
}

// uiProgressBar 绘制 4px 高的主题色进度条。
func uiProgressBar(c *ui.Context, percent float32) ui.Element {
	tk := lobetheme.TokensOf(c)
	if percent < 0 {
		percent = 0
	}
	if percent > 1 {
		percent = 1
	}
	bar := ui.Box(c).FillWidth().Height(4).Radius(2).Background(tk.BorderSecondary).Clip()
	bar.Children(func() {
		if percent > 0 {
			ui.Box(c).Height(4).WidthPercent(percent * 100).Background(tk.Primary).Transition(motion.Progress)
		}
	})
	return bar
}

// formField 绘制「标签 + 控件」的纵向表单项。
func (s *State) formField(c *ui.Context, labelKey i18n.Key, control func()) {
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		uiLabel(c, s.tr(labelKey))
		control()
	})
}
