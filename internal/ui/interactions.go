package ui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/overlay"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// pageSettingID 返回子页面在「隐藏页面」配置中的稳定标识。
func pageSettingID(p Page) string {
	switch p {
	case PageLaunch:
		return "launch"
	case PageDownloadInstall:
		return "download.install"
	case PageDownloadMod:
		return "download.mod"
	case PageDownloadModpack:
		return "download.modpack"
	case PageDownloadDataPack:
		return "download.datapack"
	case PageDownloadResourcePack:
		return "download.resourcepack"
	case PageDownloadShader:
		return "download.shader"
	case PageDownloadWorld:
		return "download.world"
	case PageDownloadFavorites:
		return "download.favorites"
	case PageDownloadClient:
		return "download.client"
	case PageDownloadOptiFine:
		return "download.optifine"
	case PageDownloadForge:
		return "download.forge"
	case PageDownloadNeoForge:
		return "download.neoforge"
	case PageDownloadFabric:
		return "download.fabric"
	case PageDownloadLegacyFabric:
		return "download.legacyfabric"
	case PageDownloadLabyMod:
		return "download.labymod"
	case PageDownloadLiteLoader:
		return "download.liteloader"
	case PageSetupLaunch:
		return "setup.launch"
	case PageSetupJava:
		return "setup.java"
	case PageSetupGameManage:
		return "setup.manage"
	case PageSetupUI:
		return "setup.ui"
	case PageSetupLanguage:
		return "setup.language"
	case PageSetupMisc:
		return "setup.misc"
	case PageSetupAbout:
		return "setup.about"
	case PageSetupUpdate:
		return "setup.update"
	case PageSetupFeedback:
		return "setup.feedback"
	case PageSetupLog:
		return "setup.log"
	case PageMultiplayer:
		return "multiplayer"
	case PageCrash:
		return "tools.crash"
	case PageTasks:
		return "tools.tasks"
	}
	return ""
}

// pageVisible 判断子页面是否显示在侧栏（F12 临时显示被隐藏的页面）。
func (s *State) pageVisible(p Page) bool {
	if s.revealHidden {
		return true
	}
	id := pageSettingID(p)
	if id == "" {
		return true
	}
	for _, hidden := range s.Settings.HiddenPages {
		if hidden == id {
			return false
		}
	}
	return true
}

// pageHidden 判断页面是否在草稿的隐藏列表中。
func (s *State) pageHiddenDraft(p Page) bool {
	id := pageSettingID(p)
	for _, hidden := range splitSettingsList(s.SettingsDraft.HiddenPages) {
		if hidden == id {
			return true
		}
	}
	return false
}

// toggleHiddenPage 在设置草稿中切换一个页面的隐藏状态。
func (s *State) toggleHiddenPage(p Page) {
	id := pageSettingID(p)
	if id == "" {
		return
	}
	existing := splitSettingsList(s.SettingsDraft.HiddenPages)
	kept := make([]string, 0, len(existing))
	found := false
	for _, h := range existing {
		if h == id {
			found = true
			continue
		}
		kept = append(kept, h)
	}
	if !found {
		kept = append(kept, id)
	}
	s.SettingsDraft.HiddenPages = strings.Join(kept, "\n")
}

// viewHiddenPagesSettings 绘制隐藏页面选择卡片。
func (s *State) viewHiddenPagesSettings(c *ui.Context) {
	tk := tokens(c)
	uiHint(c, s.tr(i18n.SettingsHiddenPagesHint))
	ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
		for _, p := range Pages() {
			p := p
			hidden := s.pageHiddenDraft(p)
			textColor, bg := tk.TextSecondary, tk.FillTertiary
			if hidden {
				textColor, bg = tk.PrimaryForeground, tk.Primary
			}
			b := ui.ButtonBase(c).Row().Height(24).Padding(0, 9, 0, 9).Radius(999).AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(bg)
			b.Children(func() {
				ui.Text(c, s.tr(LabelKey(p))).FontSize(10.5).FontWeight(600).TextColor(textColor)
			})
			if b.Clicked() {
				s.toggleHiddenPage(p)
			}
		}
	})
	s.saveRow(c)
}

// attachMenu 为元素挂载右键/上下文菜单。
func (s *State) attachMenu(c *ui.Context, target ui.Element, items []overlay.MenuItem, handle func(key string)) {
	if len(items) == 0 {
		return
	}
	if k := overlay.ContextMenu(c, target, overlay.DropdownMenuProps{Items: items}); k != "" && handle != nil {
		handle(k)
	}
}

// windowShortcut 是一条预构建的窗口快捷键；闭包只创建一次，由 MyGo 每帧重新挂载。
type windowShortcut struct {
	mods ui.Modifiers
	key  ui.Key
	run  func()
}

// initShortcuts 为指定窗口上下文构建快捷键闭包；Context 是窗口级稳定对象，同一窗口只构建一次。
func (s *State) initShortcuts(c *ui.Context) {
	if s.shortcutCtx == c && s.shortcuts != nil {
		return
	}
	s.shortcutCtx = c
	s.shortcuts = []windowShortcut{
		{ui.Cmd, ui.Key1, func() { s.SelectTab(TabLaunch) }},
		{ui.Cmd, ui.Key2, func() { s.SelectTab(TabDownload) }},
		{ui.Cmd, ui.Key3, func() { s.SelectTab(TabMultiplayer) }},
		{ui.Cmd, ui.Key4, func() { s.SelectTab(TabSetup) }},
		{ui.Cmd, ui.KeyComma, func() { s.Select(PageSetupLaunch) }},
		{ui.Cmd, ui.KeyL, func() { s.Select(PageLogs) }},
		{ui.Cmd, ui.KeyR, func() { s.refreshInstancesFromCommand() }},
		{0, ui.KeyF12, func() {
			s.revealHidden = !s.revealHidden
			c.Invalidate()
		}},
		{0, ui.KeyEscape, func() {
			if s.confirm != nil {
				s.confirmCancel()
				return
			}
			s.Back()
		}},
	}
}

// registerShortcuts 注册窗口级快捷键（每帧重建，由 MyGo 管理生命周期）。
func (s *State) registerShortcuts(c *ui.Context) {
	s.initShortcuts(c)
	for _, shortcut := range s.shortcuts {
		c.OnWindowShortcut(shortcut.mods, shortcut.key, shortcut.run)
	}
}

// refreshInstancesFromCommand 通过命令刷新实例列表快照。
func (s *State) refreshInstancesFromCommand() {
	s.spawn(func(ctx context.Context) error {
		if s.Commands.RefreshInstances == nil {
			return errActionUnavailable
		}
		return s.Commands.RefreshInstances(ctx)
	}, nil)
}

// refreshInstancesNow 在 UI 线程同步刷新实例快照，供异步任务完成回调调用。
func (s *State) refreshInstancesNow() {
	if s.Commands.RefreshInstances != nil {
		_ = s.Commands.RefreshInstances(context.Background())
	}
}

// handleDroppedFiles 处理拖入窗口的文件：按页面与扩展名路由到导入动作。
func (s *State) handleDroppedFiles(paths []string) {
	if len(paths) == 0 {
		return
	}
	path := paths[0]
	base := filepath.Base(path)
	lower := strings.ToLower(base)
	switch {
	case strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".markdown"):
		s.Settings.HomepageCustomPath = path
		s.Settings.HomepagePreset = "custom"
		s.SettingsDraft.HomepageCustomPath = path
		s.SettingsDraft.HomepagePreset = "custom"
		s.homepageCustomFor = ""
		view := s.Settings
		s.spawn(func(ctx context.Context) error {
			if s.Commands.SaveSettings == nil {
				return errActionUnavailable
			}
			return s.Commands.SaveSettings(ctx, view)
		}, nil)
	case strings.HasSuffix(lower, ".jar") && s.Page == PageInstanceSettings:
		name := s.InstanceSettingsDraft.Name
		if name == "" {
			s.LastError = s.tr(i18n.DropUnsupported)
			return
		}
		s.askConfirm(ConfirmDialog{
			Title:        s.tr(i18n.DropImportTitle),
			Body:         fmt.Sprintf(s.tr(i18n.DropImportBody), base),
			ConfirmLabel: s.tr(i18n.ActionImport),
			OnConfirm: func() {
				s.spawn(func(ctx context.Context) error {
					if s.Commands.ImportMod == nil {
						return errActionUnavailable
					}
					return s.Commands.ImportMod(ctx, name, path)
				}, func(err error) {
					if err == nil {
						s.instanceModsFor = ""
						s.loadInstanceMods()
					}
				})
			},
		})
	case strings.HasSuffix(lower, ".zip") || strings.HasSuffix(lower, ".mrpack"):
		switch s.Page {
		case PageInstances:
			s.askConfirm(ConfirmDialog{
				Title: s.tr(i18n.DropImportTitle), Body: fmt.Sprintf(s.tr(i18n.DropImportBody), base),
				ConfirmLabel: s.tr(i18n.ActionImport),
				OnConfirm: func() {
					s.importInstancePath(path)
				},
			})
		case PageSaves:
			name := s.SelectedInstance
			if name == "" {
				s.LastError = s.tr(i18n.DropUnsupported)
				return
			}
			s.askConfirm(ConfirmDialog{
				Title: s.tr(i18n.DropImportTitle), Body: fmt.Sprintf(s.tr(i18n.DropImportBody), base),
				ConfirmLabel: s.tr(i18n.ActionImport),
				OnConfirm: func() {
					s.spawn(func(ctx context.Context) error {
						if s.Commands.ImportSave == nil {
							return errActionUnavailable
						}
						return s.Commands.ImportSave(ctx, name, path)
					}, func(err error) {
						if err == nil {
							s.savesLoaded = false
							s.loadSaves()
						}
					})
				},
			})
		default:
			s.askConfirm(ConfirmDialog{
				Title: s.tr(i18n.DropImportTitle), Body: fmt.Sprintf(s.tr(i18n.DropImportBody), base),
				ConfirmLabel: s.tr(i18n.ActionImport),
				OnConfirm: func() {
					s.spawn(func(ctx context.Context) error {
						if s.Commands.ImportModpack == nil {
							return errActionUnavailable
						}
						return s.Commands.ImportModpack(ctx, path)
					}, nil)
				},
			})
		}
	default:
		s.LastError = s.tr(i18n.DropUnsupported)
	}
}

// importInstancePath 导入指定路径的实例压缩包并在成功后刷新列表。
func (s *State) importInstancePath(path string) {
	var name string
	s.spawn(func(ctx context.Context) error {
		if s.Commands.ImportInstance == nil {
			return errActionUnavailable
		}
		var err error
		name, err = s.Commands.ImportInstance(ctx, path)
		return err
	}, func(err error) {
		if err != nil {
			return
		}
		s.refreshInstancesNow()
		if s.Settings.AutoSelectInstance {
			s.SelectedInstance = name
		}
	})
}
