// Package ui 是 kusa 的表现层，基于 MyGo 的 GPU 绘制组件。
//
// 外壳为和风点阵卡片布局：纯白纸面铺疏朗点阵（18px 间距、1.7px 点径）、透明标题栏与
// 188px 左侧索引侧栏（启动页顶部是主题色启动卡）、右侧白色圆角卡片内容区。
// 导航状态、主题与页面选择都放在可单测的结构里，view 函数只负责把状态画出来；
// 业务动作一律经 app 注入的 Commands 触发，文案只来自 i18n，颜色来自 theme token
// （wordmark 的草字印标、墨色块除外）。
package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// Tab 是左侧主标签栏的标签，顺序与侧栏显示顺序一致。
type Tab int

// titleBarHeight 是纸面标题栏高度；隐藏标题栏时也是 Windows/Linux 窗口按钮占用的高度。
const titleBarHeight = 44

const (
	// titleBarPadLeft 是标题栏无系统控件时的左留白，也是 macOS 信号灯距窗口左缘的距离。
	titleBarPadLeft = 18
	// titleBarControlsGap 是标题栏内容与系统窗口控件之间的间距。
	titleBarControlsGap = 8
	// trafficLightTop 是 macOS 信号灯关闭按钮距窗口顶边的距离：
	// 14px 按钮在 44px 标题栏内垂直居中。
	trafficLightTop = (titleBarHeight - 14) / 2
)

// sidebarWidth 是索引侧栏宽度（含启动页顶部的浓缩启动区）。
const sidebarWidth = 188

const (
	// TabLaunch 是启动标签。
	TabLaunch Tab = iota
	// TabDownload 是下载标签。
	TabDownload
	// TabMultiplayer 是联机标签。
	TabMultiplayer
	// TabSetup 是设置标签。
	TabSetup
)

// Page 是主标签下的子页面与辅助页面。
type Page int

const (
	// 启动标签。
	// PageLaunch 是启动主页。
	PageLaunch Page = iota

	// 下载标签：Minecraft、社区资源、安装包三个分组。
	// PageDownloadInstall 是 Minecraft 游戏版本安装。
	PageDownloadInstall
	// PageDownloadMod 是模组下载。
	PageDownloadMod
	// PageDownloadModpack 是整合包下载与导入。
	PageDownloadModpack
	// PageDownloadDataPack 是数据包下载。
	PageDownloadDataPack
	// PageDownloadResourcePack 是资源包下载。
	PageDownloadResourcePack
	// PageDownloadShader 是光影包下载。
	PageDownloadShader
	// PageDownloadWorld 是世界下载。
	PageDownloadWorld
	// PageDownloadFavorites 是收藏夹。
	PageDownloadFavorites
	// PageDownloadClient 是 Minecraft 安装包。
	PageDownloadClient
	// PageDownloadOptiFine 是 OptiFine 安装。
	PageDownloadOptiFine
	// PageDownloadForge 是 Forge 安装。
	PageDownloadForge
	// PageDownloadNeoForge 是 NeoForge 安装。
	PageDownloadNeoForge
	// PageDownloadFabric 是 Fabric 安装。
	PageDownloadFabric
	// PageDownloadLegacyFabric 是 Legacy Fabric 安装。
	PageDownloadLegacyFabric
	// PageDownloadLabyMod 是 LabyMod 安装。
	PageDownloadLabyMod
	// PageDownloadLiteLoader 是 LiteLoader 安装。
	PageDownloadLiteLoader

	// 设置标签：游戏、工具、启动器、关于四个分组。
	// PageSetupLaunch 是启动设置。
	PageSetupLaunch
	// PageSetupJava 是 Java 设置。
	PageSetupJava
	// PageSetupGameManage 是游戏管理设置。
	PageSetupGameManage
	// PageSetupUI 是个性化设置。
	PageSetupUI
	// PageSetupLanguage 是语言设置。
	PageSetupLanguage
	// PageSetupMisc 是杂项设置。
	PageSetupMisc
	// PageSetupAbout 是软件信息。
	PageSetupAbout
	// PageSetupUpdate 是软件更新。
	PageSetupUpdate
	// PageSetupFeedback 是反馈。
	PageSetupFeedback
	// PageSetupLog 是查看日志。
	PageSetupLog

	// 联机标签。
	// PageMultiplayer 是联机大厅：组网与服务器列表。
	PageMultiplayer
	// PageCrash 是崩溃分析（辅助页）。
	PageCrash
	// PageTasks 是任务与速度（辅助页）。
	PageTasks

	// 辅助页面（标题栏显示返回按钮）。
	// PageInstances 是实例选择。
	PageInstances
	// PageLogs 是实时日志。
	PageLogs
	// PageHelp 是帮助。
	PageHelp
	// PageAccounts 是账号管理。
	PageAccounts
	// PageInstanceSettings 是实例设置。
	PageInstanceSettings
	// PageSaves 是存档管理。
	PageSaves
)

// pageInfo 描述一个页面的位置与抬头副标题。
type pageInfo struct {
	page    Page
	tab     Tab
	group   i18n.Key
	label   i18n.Key
	tagline i18n.Key
}

// pageCatalog 是主标签子页的顺序与分组唯一来源。
var pageCatalog = []pageInfo{
	{PageLaunch, TabLaunch, "", i18n.TabLaunch, i18n.TaglineLaunch},

	{PageDownloadInstall, TabDownload, "", i18n.NavDownloadMinecraft, i18n.TaglineDownloadInstall},
	{PageDownloadMod, TabDownload, i18n.GroupCommunity, i18n.NavDownloadMod, i18n.TaglineDownloadMod},
	{PageDownloadModpack, TabDownload, i18n.GroupCommunity, i18n.NavDownloadModpack, i18n.TaglineDownloadModpack},
	{PageDownloadDataPack, TabDownload, i18n.GroupCommunity, i18n.NavDownloadDataPack, i18n.TaglineDownloadDataPack},
	{PageDownloadResourcePack, TabDownload, i18n.GroupCommunity, i18n.NavDownloadResourcePack, i18n.TaglineDownloadResourcePack},
	{PageDownloadShader, TabDownload, i18n.GroupCommunity, i18n.NavDownloadShader, i18n.TaglineDownloadShader},
	{PageDownloadWorld, TabDownload, i18n.GroupCommunity, i18n.NavDownloadWorld, i18n.TaglineDownloadWorld},
	{PageDownloadFavorites, TabDownload, i18n.GroupCommunity, i18n.NavDownloadFavorites, i18n.TaglineDownloadFavorites},

	{PageDownloadClient, TabDownload, i18n.GroupInstallation, i18n.NavDownloadClient, i18n.TaglineDownloadClient},
	{PageDownloadOptiFine, TabDownload, i18n.GroupInstallation, i18n.NavDownloadOptiFine, i18n.TaglineDownloadOptiFine},
	{PageDownloadForge, TabDownload, i18n.GroupInstallation, i18n.NavDownloadForge, i18n.TaglineDownloadForge},
	{PageDownloadNeoForge, TabDownload, i18n.GroupInstallation, i18n.NavDownloadNeoForge, i18n.TaglineDownloadNeoForge},
	{PageDownloadFabric, TabDownload, i18n.GroupInstallation, i18n.NavDownloadFabric, i18n.TaglineDownloadFabric},
	{PageDownloadLegacyFabric, TabDownload, i18n.GroupInstallation, i18n.NavDownloadLegacyFabric, i18n.TaglineDownloadLegacyFabric},
	{PageDownloadLabyMod, TabDownload, i18n.GroupInstallation, i18n.NavDownloadLabyMod, i18n.TaglineDownloadLabyMod},
	{PageDownloadLiteLoader, TabDownload, i18n.GroupInstallation, i18n.NavDownloadLiteLoader, i18n.TaglineDownloadLiteLoader},

	{PageSetupLaunch, TabSetup, i18n.GroupGame, i18n.NavSetupLaunch, i18n.TaglineSetupLaunch},
	{PageSetupJava, TabSetup, i18n.GroupGame, i18n.NavSetupJava, i18n.TaglineSetupJava},
	{PageSetupGameManage, TabSetup, i18n.GroupGame, i18n.NavSetupGameManage, i18n.TaglineSetupGameManage},
	{PageSetupUI, TabSetup, i18n.GroupLauncher, i18n.NavSetupUI, i18n.TaglineSetupUI},
	{PageSetupLanguage, TabSetup, i18n.GroupLauncher, i18n.NavSetupLanguage, i18n.TaglineSetupLanguage},
	{PageSetupMisc, TabSetup, i18n.GroupLauncher, i18n.NavSetupMisc, i18n.TaglineSetupMisc},
	{PageSetupAbout, TabSetup, i18n.GroupAbout, i18n.NavSetupAbout, i18n.TaglineSetupAbout},
	{PageSetupUpdate, TabSetup, i18n.GroupAbout, i18n.NavSetupUpdate, i18n.TaglineSetupUpdate},
	{PageSetupFeedback, TabSetup, i18n.GroupAbout, i18n.NavSetupFeedback, i18n.TaglineSetupFeedback},
	{PageSetupLog, TabSetup, i18n.GroupAbout, i18n.NavSetupLog, i18n.TaglineSetupLog},

	{PageMultiplayer, TabMultiplayer, "", i18n.NavToolsLobby, i18n.TaglineMultiplayer},
}

// auxCatalog 是辅助页面的顺序与文案唯一来源。
var auxCatalog = []pageInfo{
	{PageInstances, -1, "", i18n.NavInstances, i18n.TaglineInstances},
	{PageLogs, -1, "", i18n.NavLogs, i18n.TaglineLogs},
	{PageHelp, -1, "", i18n.NavHelp, i18n.TaglineHelp},
	{PageAccounts, -1, "", i18n.NavAccounts, i18n.TaglineAccounts},
	{PageInstanceSettings, -1, "", i18n.NavInstanceSettings, i18n.TaglineInstanceSettings},
	{PageSaves, -1, "", i18n.NavSaves, i18n.TaglineSaves},
	{PageCrash, -1, "", i18n.NavCrash, i18n.TaglineCrash},
	{PageTasks, -1, "", i18n.NavTasks, i18n.TaglineTasks},
}

// tabCatalog 是侧栏标签的顺序与文案唯一来源。
var tabCatalog = []struct {
	tab Tab
	key i18n.Key
}{
	{TabLaunch, i18n.TabLaunch},
	{TabDownload, i18n.TabDownload},
	{TabMultiplayer, i18n.TabMultiplayer},
	{TabSetup, i18n.TabSetup},
}

// View 是窗口的根视图，MyGo 每帧调用它。
func (s *State) View(c *ui.Context) {
	s.drainEvents()
	s.refreshLiveState()
	s.applyTheme(c)
	s.registerShortcuts(c)
	tk := lobetheme.TokensOf(c)
	s.beatTheme(tk)

	root := ui.Column(c).Fill().Background(tk.BgBase).
		Draw(func(p *ui.Painter, r ui.Rect) {
			drawPaperDots(p, r, tk)
			drawPaperWatermark(p, r, tk)
		})
	root.Children(func() {
		s.viewTitleBar(c)
		ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
			s.viewSidebar(c)
			ui.Column(c).Grow(1).Basis(0).Children(func() {
				s.pageBody(c)
			})
		})
		if s.Tasks.Active > 0 {
			s.floatingTasksButton(c)
		}
		if s.themeRun > 0 {
			s.themeFlash(c)
		}
		s.viewConfirm(c)
		s.flushToasts(c)
		feedback.ToastHost(c, feedback.ToastHostProps{Placement: feedback.ToastBottomRight})
	})
}

// applyTheme 在当前帧应用主题。
func (s *State) applyTheme(c *ui.Context) {
	if s.Theme != nil {
		s.Theme.Apply(c)
	}
}

// pageKey 是页面内容容器的稳定标识：换页时让旧页出场、新页入场。
type pageKey struct{ page Page }

// themeFlashKey 是主题过渡关键帧的键：按运行编号区分，避免下一次切换从上一次的进度 1 继续。
type themeFlashKey uint64

// tabLabelKey 返回主标签的文案 key。
func tabLabelKey(tab Tab) i18n.Key {
	for _, item := range tabCatalog {
		if item.tab == tab {
			return item.key
		}
	}
	return i18n.TabLaunch
}

// titleText 返回标题栏中显示的路径：主标签 / 子页（英文大写与等宽呈现）。
func (s *State) titleText() string {
	tab := s.railTab()
	tabKey := tabLabelKey(tab)
	parts := []string{s.tr(tabKey)}
	if pageKey := LabelKey(s.Page); pageKey != "" && pageKey != tabKey {
		parts = append(parts, s.tr(pageKey))
	}
	return strings.ToUpper(strings.Join(parts, " / "))
}

// pageHeader 绘制页面抬头：主色圆点 + 英文路径眉题，页面名与灰色续句组成两行大标题。
func (s *State) pageHeader(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	tab := s.railTab()
	tabKey := tabLabelKey(tab)
	pageKey := LabelKey(s.Page)
	en := i18n.New(i18n.LangEnglish)
	eyebrow := fmt.Sprintf("%02d / %s", int(tab)+1, strings.ToUpper(en.T(tabKey)))
	if pageKey != "" && pageKey != tabKey {
		eyebrow += " · " + strings.ToUpper(en.T(pageKey))
	}
	ui.Column(c).FillWidth().Gap(0).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			mark := ui.Box(c).Size(14, 14).Shrink(0)
			markColor := mark.AnimateColor("head-dot", tk.Primary, motion.ThemeColor)
			mark.Draw(func(p *ui.Painter, r ui.Rect) { drawGrassMark(p, r, markColor) })
			eb := ui.Text(c, eyebrow).FontSize(7.5).LetterSpacing(2.2).Font(monoFont).SingleLine()
			eb.TextColor(eb.AnimateColor("head-eyebrow", tk.TextTertiary, motion.ThemeColor))
		})
		lead := ui.Text(c, s.tr(pageKey)).FontSize(27).FontWeight(700).LetterSpacing(-0.4).SingleLine()
		lead.TextColor(lead.AnimateColor("head-lead", tk.Text, motion.ThemeColor))
		if info, ok := lookupPage(s.Page); ok && info.tagline != "" {
			ui.Text(c, s.tr(info.tagline)).FontSize(27).FontWeight(700).LetterSpacing(-0.4).
				TextColor(tk.TextQuaternary).SingleLine()
		}
	})
}

// pageBody 绘制右侧滚动内容区：页面抬头、错误条与圆角卡片分节；点阵由窗口根视图统一绘制。
func (s *State) pageBody(c *ui.Context) {
	layout.ScrollArea(c, layout.ScrollAreaProps{}, func() {
		col := ui.Column(c).Key(pageKey{s.Page}).FillWidth().Transition(motion.Page).Padding(16, 26, 14, 24).Gap(10)
		col.Children(func() {
			s.pageHeader(c)
			s.uiErrorBanner(c)
			s.pageContent(c)
		})
	}).Fill()
}

// pageContent 按当前页分发到具体页面。
func (s *State) pageContent(c *ui.Context) {
	switch s.Page {
	case PageLaunch:
		s.viewLaunch(c)
	case PageInstances:
		s.viewInstances(c)
	case PageLogs:
		s.viewLogs(c)
	case PageCrash:
		s.viewCrash(c)
	case PageHelp:
		s.viewHelp(c)
	case PageAccounts:
		s.viewAccounts(c)
	case PageInstanceSettings:
		s.viewInstanceSettings(c)
	case PageSaves:
		s.viewSaves(c)
	case PageTasks:
		s.viewTasks(c)
	case PageMultiplayer:
		s.viewMultiplayer(c)
	default:
		if s.Page >= PageDownloadInstall && s.Page <= PageDownloadLiteLoader {
			s.viewDownload(c)
			return
		}
		s.viewSetup(c)
	}
}
