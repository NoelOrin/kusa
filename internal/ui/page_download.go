package ui

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// DownloadDraft 是下载页的安装与整合包草稿。
type DownloadDraft struct {
	VersionID string
	// InstanceName 是安装向导配置的实例名。
	InstanceName  string
	LoaderID      string
	LoaderVersion string
	// OptiFineVersion / LiteLoaderVersion 是叠加的附加加载器版本。
	OptiFineVersion   string
	LiteLoaderVersion string
	// OptiFineRequiresForge / OptiFineRequiresNeoForge 是选中 OptiFine 条目的兼容要求。
	OptiFineRequiresForge    string
	OptiFineRequiresNeoForge string
	// Isolated 表示安装时是否开启版本隔离。
	Isolated bool
	// InstanceLocation 是安装时选择的实例父文件夹；空表示默认实例根目录。
	InstanceLocation string
	// AddonFiles 记录用户为附加组件选择的文件 ID；AddonOff 记录用户清除了自动选择。
	AddonFiles map[string]string
	// AddonNames 记录所选附加组件文件的展示名。
	AddonNames  map[string]string
	AddonOff    map[string]bool
	ModpackPath string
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
	case s.Page == PageDownloadInstall:
		s.viewInstallWizard(c)
	case s.Page == PageDownloadClient:
		s.viewClientPackagePage(c)
	case isLoaderPackagePage(s.Page):
		s.viewLoaderPackagePage(c)
	case s.Page == PageDownloadFavorites:
		s.viewCompFavorites(c)
	case isCommunityDownloadPage(s.Page):
		s.viewCommunityPage(c)
	default:
		s.viewSetup(c)
	}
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
