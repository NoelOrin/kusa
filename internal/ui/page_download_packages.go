package ui

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// packageGamePageSize 是加载器安装包页每组展示的游戏版本数量。
const packageGamePageSize = 12

// isLoaderPackagePage 判断是否安装包分组下的加载器页面。
func isLoaderPackagePage(p Page) bool {
	switch p {
	case PageDownloadOptiFine, PageDownloadForge, PageDownloadNeoForge, PageDownloadCleanroom,
		PageDownloadFabric, PageDownloadLegacyFabric, PageDownloadLabyMod, PageDownloadLiteLoader:
		return true
	default:
		return false
	}
}

// packageLoaderID 返回加载器安装包页面对应的加载器标识。
func packageLoaderID(p Page) string {
	switch p {
	case PageDownloadOptiFine:
		return "optifine"
	case PageDownloadForge:
		return "forge"
	case PageDownloadNeoForge:
		return "neoforge"
	case PageDownloadCleanroom:
		return "cleanroom"
	case PageDownloadFabric:
		return "fabric"
	case PageDownloadLegacyFabric:
		return "legacyfabric"
	case PageDownloadLabyMod:
		return "labymod"
	case PageDownloadLiteLoader:
		return "liteloader"
	default:
		return ""
	}
}

// packageLoaderMeta 返回加载器页面的简介文案与官网地址。
func packageLoaderMeta(loaderID string) (titleKey, introKey i18n.Key, website string) {
	switch loaderID {
	case "forge":
		return i18n.NavDownloadForge, i18n.DownloadForgeIntro, "https://files.minecraftforge.net"
	case "neoforge":
		return i18n.NavDownloadNeoForge, i18n.DownloadNeoForgeIntro, "https://neoforged.net/"
	case "fabric":
		return i18n.NavDownloadFabric, i18n.DownloadFabricIntro, "https://www.fabricmc.net"
	case "legacyfabric":
		return i18n.NavDownloadLegacyFabric, i18n.DownloadLegacyFabricIntro, "https://legacyfabric.net/"
	case "optifine":
		return i18n.NavDownloadOptiFine, i18n.DownloadOptiFineIntro, "https://optifine.net"
	case "liteloader":
		return i18n.NavDownloadLiteLoader, i18n.DownloadLiteLoaderIntro, "https://www.liteloader.com"
	case "labymod":
		return i18n.NavDownloadLabyMod, i18n.DownloadLabyModIntro, "https://labymod.net"
	case "cleanroom":
		return i18n.NavDownloadCleanroom, i18n.DownloadCleanroomIntro, "https://cleanroommc.com/zh/"
	default:
		return "", "", ""
	}
}

// packageLoaderIsFlat 判断该加载器的安装器列表是否与游戏版本无关。
func packageLoaderIsFlat(loaderID string) bool {
	switch loaderID {
	case "fabric", "legacyfabric", "labymod":
		return true
	}
	return false
}

// preparePackagePage 在切换加载器页面时重置分页与展开的版本。
func (s *State) preparePackagePage(loaderID string) {
	if s.packageLoaderFor == loaderID {
		return
	}
	s.packageLoaderFor = loaderID
	s.packageOpenGame = ""
	s.packageGamePage = 0
	s.clearPackageVersions()
}

// clearPackageVersions 清空安装包版本列表与异步状态。
func (s *State) clearPackageVersions() {
	s.packageVersions = nil
	s.packageVersionsKey = ""
	s.packageVersionsLoading = false
	s.packageVersionsErr = ""
}

// ensurePackageVersions 异步加载指定加载器（与游戏版本）的安装包版本列表。
func (s *State) ensurePackageVersions(loaderID, gameVersion string) {
	if s.Commands.ListPackageVersions == nil {
		return
	}
	key := loaderID + "@" + gameVersion
	if s.packageVersionsKey == key || s.packageVersionsLoading || s.packageVersionsErr != "" {
		return
	}
	s.packageVersionsKey = key
	s.packageVersionsLoading = true
	s.packageVersionsErr = ""
	s.packageVersions = nil
	var list []PackageVersionView
	s.spawn(func(ctx context.Context) error {
		var err error
		list, err = s.Commands.ListPackageVersions(ctx, loaderID, gameVersion)
		return err
	}, func(err error) {
		if s.packageVersionsKey != key {
			return
		}
		s.packageVersionsLoading = false
		if err != nil {
			s.packageVersionsErr = err.Error()
			return
		}
		s.packageVersions = list
	})
}

// retryPackageVersions 重试加载安装包版本列表。
func (s *State) retryPackageVersions(loaderID, gameVersion string) {
	if s.packageVersionsLoading {
		return
	}
	s.packageVersionsKey = ""
	s.packageVersionsErr = ""
	s.ensurePackageVersions(loaderID, gameVersion)
}

// viewClientPackagePage 绘制「安装包 → Minecraft」：分类版本列表，行内操作另存版本/服务端/更新日志。
func (s *State) viewClientPackagePage(c *ui.Context) {
	s.ensureMinecraftVersions()
	if len(s.MinecraftVersions) == 0 {
		s.packageLoadingCard(c, i18n.DownloadVersionsLoading, i18n.DownloadVersionsError, s.VersionsErr, func() { s.retryMinecraftVersions() })
		return
	}
	byCategory := s.installVersionsByCategory()
	latest := s.latestVersions(byCategory)
	if len(latest) > 0 {
		uiCard(c, s.tr(i18n.DownloadLatestVersions), func() {
			for _, item := range latest {
				v, lore := item.v, item.lore
				s.packageVersionRow(c, v, lore, versionIcon(v))
			}
		})
	}
	for _, category := range versionCategories {
		items := byCategory[category]
		if len(items) == 0 {
			continue
		}
		category := category
		open := s.installOpenCategory == string(category)
		uiCard(c, "", func() {
			s.packageGroupHeader(c, fmt.Sprintf("%s (%d)", s.tr(versionCategoryLabelKey(category)), len(items)), open, func() {
				if open {
					s.installOpenCategory = ""
				} else {
					s.installOpenCategory = string(category)
				}
			})
			if open {
				uiHint(c, s.tr(i18n.DownloadVersionPackagesHint))
				for _, v := range items {
					v := v
					s.packageVersionRow(c, v, fmt.Sprintf(s.tr(i18n.DownloadReleaseDate), formatVersionDate(v.ReleaseTime)), versionIcon(v))
				}
			}
		})
	}
}

// packageLoadingCard 绘制安装包页面的加载/错误卡片。
func (s *State) packageLoadingCard(c *ui.Context, loadingKey, errorKey i18n.Key, errMsg string, retry func()) {
	uiCard(c, "", func() {
		if errMsg != "" {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				uiHint(c, fmt.Sprintf(s.tr(errorKey), errMsg))
				if btn := uiLinkButton(c, s.tr(i18n.ActionRetry)); btn.Clicked() && retry != nil {
					retry()
				}
			})
			return
		}
		uiHint(c, s.tr(loadingKey))
	})
}

// packageGroupHeader 绘制可折叠分组标题行。
func (s *State) packageGroupHeader(c *ui.Context, title string, open bool, toggle func()) {
	tk := lobetheme.TokensOf(c)
	header := ui.ButtonBase(c).Row().FillWidth().AlignItems(ui.Center).Gap(8).Padding(4, 4).Radius(10).Cursor(ui.CursorPointer)
	if header.Hovered() {
		header = header.Background(tk.FillSecondary)
	}
	header.Children(func() {
		icon := lucide.ChevronRight()
		if open {
			icon = lucide.ChevronDown()
		}
		ui.Icon(c, icon).FontSize(15).TextColor(tk.TextSecondary)
		ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(tk.Text).Grow(1).Basis(0).SingleLine()
	})
	if header.Clicked() && toggle != nil {
		toggle()
	}
}

// packageVersionRow 绘制 Minecraft 安装包版本行：点击主区域另存版本，右侧按钮下载服务端与查看更新日志。
func (s *State) packageVersionRow(c *ui.Context, v VersionOptionView, info string, icon *ui.SVG) {
	tk := lobetheme.TokensOf(c)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Children(func() {
		row := ui.ButtonBase(c).Row().Grow(1).Basis(0).AlignItems(ui.Center).Gap(10).Padding(6, 8).Radius(10).Cursor(ui.CursorPointer).Transition(motion.Fade)
		if row.Hovered() {
			row = row.Background(tk.FillSecondary)
		}
		row.Children(func() {
			s.versionBadge(c, icon)
			ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
				ui.Text(c, v.ID).FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine()
				if info != "" {
					ui.Text(c, info).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
				}
			})
		})
		if row.Clicked() {
			s.saveMinecraftVersion(v.ID)
		}
		if btn := uiTitleButton(c, lucide.Server(), 26); btn.Clicked() {
			s.saveMinecraftServer(v.ID)
		}
		if btn := uiTitleButton(c, lucide.Info(), 26); btn.Clicked() {
			s.openMinecraftChangelog(v.ID)
		}
	})
}

// viewLoaderPackagePage 绘制「安装包」分组下的加载器页面：简介卡 + 版本列表。
func (s *State) viewLoaderPackagePage(c *ui.Context) {
	loaderID := packageLoaderID(s.Page)
	if loaderID == "" {
		return
	}
	s.preparePackagePage(loaderID)
	titleKey, introKey, website := packageLoaderMeta(loaderID)
	uiCard(c, s.tr(titleKey)+" "+s.tr(i18n.DownloadIntroLabel), func() {
		uiHint(c, s.tr(introKey))
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			if website != "" {
				if btn := uiButtonSecondary(c, s.tr(i18n.DownloadLoaderOpenWebsite)); btn.Clicked() {
					s.openURL(website)
				}
			}
		})
	})
	if loaderID == "cleanroom" {
		uiCard(c, s.tr(i18n.DownloadNoAvailableVersion), func() {
			uiHint(c, s.tr(i18n.DownloadLoaderUnsupported))
		})
		return
	}

	if packageLoaderIsFlat(loaderID) {
		s.ensurePackageVersions(loaderID, "")
		uiCard(c, fmt.Sprintf(s.tr(i18n.DownloadAllVersions), len(s.packageVersions)), func() {
			s.packageVersionList(c, loaderID, "")
		})
		return
	}
	s.ensureMinecraftVersions()
	if len(s.MinecraftVersions) == 0 {
		s.packageLoadingCard(c, i18n.DownloadVersionsLoading, i18n.DownloadVersionsError, s.VersionsErr, func() { s.retryMinecraftVersions() })
		return
	}
	var gameVersions []VersionOptionView
	for _, v := range s.MinecraftVersions {
		if loaderApplicable(loaderID, v.ID) {
			gameVersions = append(gameVersions, v)
		}
	}
	sort.SliceStable(gameVersions, func(i, j int) bool {
		return versionTime(gameVersions[i].ReleaseTime).After(versionTime(gameVersions[j].ReleaseTime))
	})
	if len(gameVersions) == 0 {
		uiCard(c, s.tr(i18n.DownloadNoAvailableVersion), func() { uiHint(c, s.tr(i18n.DownloadLoaderUnsupported)) })
		return
	}
	totalPages := (len(gameVersions) + packageGamePageSize - 1) / packageGamePageSize
	if s.packageGamePage >= totalPages {
		s.packageGamePage = totalPages - 1
	}
	if s.packageGamePage < 0 {
		s.packageGamePage = 0
	}
	start := s.packageGamePage * packageGamePageSize
	end := start + packageGamePageSize
	if end > len(gameVersions) {
		end = len(gameVersions)
	}
	for _, gameVersion := range gameVersions[start:end] {
		gv := gameVersion
		open := s.packageOpenGame == gv.ID
		uiCard(c, "", func() {
			s.packageGroupHeader(c, gv.ID, open, func() {
				if open {
					s.packageOpenGame = ""
					s.clearPackageVersions()
					return
				}
				s.packageOpenGame = gv.ID
				s.clearPackageVersions()
				s.ensurePackageVersions(loaderID, gv.ID)
			})
			if open {
				s.ensurePackageVersions(loaderID, gv.ID)
				s.packageVersionList(c, loaderID, gv.ID)
			}
		})
	}
	if totalPages > 1 {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			if s.packageGamePage > 0 {
				if btn := uiButtonSecondary(c, s.tr(i18n.CompPagePrev)); btn.Clicked() {
					s.packageGamePage--
				}
			}
			uiHint(c, fmt.Sprintf(s.tr(i18n.CompPageInfo), s.packageGamePage+1, totalPages))
			if s.packageGamePage+1 < totalPages {
				if btn := uiButtonSecondary(c, s.tr(i18n.CompPageNext)); btn.Clicked() {
					s.packageGamePage++
				}
			}
		})
	}
}

// packageVersionList 绘制指定加载器的安装器版本列表及加载/错误状态。
func (s *State) packageVersionList(c *ui.Context, loaderID, gameVersion string) {
	tk := lobetheme.TokensOf(c)
	key := loaderID + "@" + gameVersion
	switch {
	case s.packageVersionsLoading && s.packageVersionsKey == key:
		uiHint(c, s.tr(i18n.DownloadLoaderGetting))
	case s.packageVersionsErr != "":
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			uiHint(c, fmt.Sprintf(s.tr(i18n.DownloadLoaderVersionFailed), s.packageVersionsErr))
			if btn := uiLinkButton(c, s.tr(i18n.ActionRetry)); btn.Clicked() {
				s.retryPackageVersions(loaderID, gameVersion)
			}
		})
	case len(s.packageVersions) == 0:
		uiHint(c, s.tr(i18n.DownloadLoaderNoVersion))
	default:
		for _, pv := range s.packageVersions {
			pv := pv
			row := ui.ButtonBase(c).Row().FillWidth().AlignItems(ui.Center).Gap(8).Padding(6, 8).Radius(10).Cursor(ui.CursorPointer)
			if row.Hovered() {
				row = row.Background(tk.FillSecondary)
			}
			row.Children(func() {
				ui.Icon(c, lucide.Download()).FontSize(14).TextColor(tk.Primary)
				ui.Text(c, pv.Version).FontSize(12.5).TextColor(tk.Text).Grow(1).Basis(0).SingleLine()
				if pv.ReleaseType != "" {
					ui.Text(c, pv.ReleaseType).FontSize(10).TextColor(tk.TextTertiary).SingleLine()
				}
			})
			if row.Clicked() {
				s.saveLoaderPackage(loaderID, gameVersion, pv.Version)
			}
		}
	}
}

// saveMinecraftVersion 另存 Minecraft 版本核心文件。
func (s *State) saveMinecraftVersion(versionID string) {
	s.spawn(func(ctx context.Context) error {
		if s.Commands.SaveMinecraftVersion == nil {
			return errActionUnavailable
		}
		return s.Commands.SaveMinecraftVersion(ctx, versionID)
	}, nil)
}

// saveMinecraftServer 下载指定版本的服务端核心。
func (s *State) saveMinecraftServer(versionID string) {
	s.spawn(func(ctx context.Context) error {
		if s.Commands.SaveMinecraftServer == nil {
			return errActionUnavailable
		}
		return s.Commands.SaveMinecraftServer(ctx, versionID)
	}, nil)
}

// saveLoaderPackage 保存指定加载器版本的安装器。
func (s *State) saveLoaderPackage(loaderID, gameVersion, version string) {
	s.spawn(func(ctx context.Context) error {
		if s.Commands.SaveLoaderPackage == nil {
			return errActionUnavailable
		}
		return s.Commands.SaveLoaderPackage(ctx, loaderID, gameVersion, version)
	}, nil)
}

// openMinecraftChangelog 用 Minecraft Wiki 搜索打开版本更新日志，对应 PCL CE 的更新日志按钮。
func (s *State) openMinecraftChangelog(versionID string) {
	target := "https://minecraft.wiki/w/Special:Search?search=" + url.QueryEscape("Java Edition "+strings.TrimSpace(versionID))
	s.openURL(target)
}
