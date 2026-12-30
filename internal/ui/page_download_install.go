package ui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/mc/instance"
	"github.com/NoelOrin/kusa/internal/mc/version"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// installLoaderOption 是安装向导的一张加载器卡片。
type installLoaderOption struct {
	kind  string
	label i18n.Key
}

// installLoaderOptions 与 PCL CE 安装配置页一致：按固定顺序排列主加载器与附加加载器。
var installLoaderOptions = []installLoaderOption{
	{kind: "forge", label: i18n.NavDownloadForge},
	{kind: "neoforge", label: i18n.NavDownloadNeoForge},
	{kind: "fabric", label: i18n.NavDownloadFabric},
	{kind: "legacyfabric", label: i18n.NavDownloadLegacyFabric},
	{kind: "labymod", label: i18n.NavDownloadLabyMod},
	{kind: "optifine", label: i18n.NavDownloadOptiFine},
	{kind: "liteloader", label: i18n.NavDownloadLiteLoader},
}

// versionCategories 是版本列表的固定分类顺序。
var versionCategories = []version.Category{
	version.CategoryRelease, version.CategorySnapshot, version.CategoryOld, version.CategoryAprilFools,
}

// viewInstallWizard 绘制 Minecraft 安装页：未选版本时展示版本分类，选定后进入配置阶段。
func (s *State) viewInstallWizard(c *ui.Context) {
	if s.downloadConfiguring && s.Download.VersionID != "" {
		s.viewInstallConfig(c)
		return
	}
	s.viewInstallSelect(c)
}

// viewInstallSelect 绘制版本选择阶段：最新版本置顶，其余分类折叠展示。
func (s *State) viewInstallSelect(c *ui.Context) {
	s.ensureMinecraftVersions()
	if len(s.MinecraftVersions) == 0 {
		uiCard(c, s.tr(i18n.DownloadInstallTitle), func() {
			if s.VersionsErr != "" {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					uiHint(c, fmt.Sprintf(s.tr(i18n.DownloadVersionsError), s.VersionsErr))
					if btn := uiLinkButton(c, s.tr(i18n.ActionRetry)); btn.Clicked() {
						s.retryMinecraftVersions()
					}
				})
			} else {
				uiHint(c, s.tr(i18n.DownloadVersionsLoading))
			}
		})
		return
	}

	byCategory := s.installVersionsByCategory()
	latest := s.latestVersions(byCategory)
	if len(latest) > 0 {
		uiCard(c, s.tr(i18n.DownloadLatestVersions), func() {
			for _, item := range latest {
				v, lore := item.v, item.lore
				s.minecraftVersionRow(c, v, lore, versionIcon(v), func() { s.selectInstallVersion(v) })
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
				ui.Text(c, fmt.Sprintf("%s (%d)", s.tr(versionCategoryLabelKey(category)), len(items))).FontSize(13).FontWeight(600).TextColor(tk.Text).Grow(1).Basis(0).SingleLine()
			})
			if header.Clicked() {
				if open {
					s.installOpenCategory = ""
				} else {
					s.installOpenCategory = string(category)
				}
			}
			if open {
				for _, v := range items {
					v := v
					s.minecraftVersionRow(c, v, fmt.Sprintf(s.tr(i18n.DownloadReleaseDate), formatVersionDate(v.ReleaseTime)), versionIcon(v), func() { s.selectInstallVersion(v) })
				}
			}
		})
	}
}

type latestVersionEntry struct {
	v    VersionOptionView
	lore string
}

// latestVersions 取最新正式版，并在快照更新时附上最新预览版。
func (s *State) latestVersions(byCategory map[version.Category][]VersionOptionView) []latestVersionEntry {
	var out []latestVersionEntry
	releases := byCategory[version.CategoryRelease]
	snapshots := byCategory[version.CategorySnapshot]
	var latestRelease VersionOptionView
	var hasRelease bool
	if len(releases) > 0 {
		latestRelease, hasRelease = releases[0], true
		out = append(out, latestVersionEntry{
			v:    latestRelease,
			lore: fmt.Sprintf(s.tr(i18n.DownloadLatestRelease), formatVersionDate(latestRelease.ReleaseTime)),
		})
	}
	if len(snapshots) > 0 {
		latestSnapshot := snapshots[0]
		if !hasRelease || versionTime(latestSnapshot.ReleaseTime).After(versionTime(latestRelease.ReleaseTime)) {
			out = append(out, latestVersionEntry{
				v:    latestSnapshot,
				lore: fmt.Sprintf(s.tr(i18n.DownloadLatestSnapshot), formatVersionDate(latestSnapshot.ReleaseTime)),
			})
		}
	}
	return out
}

// installVersionsByCategory 按发布时间倒序给版本分组。
func (s *State) installVersionsByCategory() map[version.Category][]VersionOptionView {
	byCategory := make(map[version.Category][]VersionOptionView)
	for _, v := range s.MinecraftVersions {
		category := version.Classify(version.Summary{ID: v.ID, Type: v.Type, ReleaseTime: v.ReleaseTime})
		byCategory[category] = append(byCategory[category], v)
	}
	for category := range byCategory {
		items := byCategory[category]
		sort.SliceStable(items, func(i, j int) bool {
			return versionTime(items[i].ReleaseTime).After(versionTime(items[j].ReleaseTime))
		})
	}
	return byCategory
}

// versionCategoryLabelKey 返回分类的界面文案 key。
func versionCategoryLabelKey(category version.Category) i18n.Key {
	switch category {
	case version.CategoryRelease:
		return i18n.DownloadCategoryRelease
	case version.CategorySnapshot:
		return i18n.DownloadCategorySnapshot
	case version.CategoryAprilFools:
		return i18n.DownloadCategoryAprilFools
	default:
		return i18n.DownloadCategoryOld
	}
}

// versionTime 把 RFC3339 发布时间转成时间；无效时返回零值。
func versionTime(raw string) time.Time {
	if raw == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}
	}
	return t
}

// formatVersionDate 把发布时间格式化为本地日期。
func formatVersionDate(raw string) string {
	t := versionTime(raw)
	if t.IsZero() {
		return raw
	}
	return t.Local().Format("2006-01-02")
}

// versionIcon 按版本分类返回行首图标，对应 PCL CE 的方块图标语义。
func versionIcon(v VersionOptionView) *ui.SVG {
	switch version.Classify(version.Summary{ID: v.ID, Type: v.Type, ReleaseTime: v.ReleaseTime}) {
	case version.CategoryRelease:
		return lucide.Package()
	case version.CategorySnapshot:
		return lucide.Sparkles()
	case version.CategoryAprilFools:
		return lucide.Puzzle()
	default:
		return lucide.Layers()
	}
}

// minecraftVersionRow 绘制一行游戏版本：左侧图标、版本号与说明，整行可点击。
func (s *State) minecraftVersionRow(c *ui.Context, v VersionOptionView, info string, icon *ui.SVG, onSelect func()) {
	tk := lobetheme.TokensOf(c)
	b := ui.ButtonBase(c).Row().FillWidth().AlignItems(ui.Center).Gap(10).Padding(6, 8).Radius(10).Cursor(ui.CursorPointer).Transition(motion.Fade)
	if b.Hovered() {
		b = b.Background(tk.FillSecondary)
	}
	b.Children(func() {
		s.versionBadge(c, icon)
		ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
			ui.Text(c, v.ID).FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine()
			if info != "" {
				ui.Text(c, info).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
			}
		})
	})
	if b.Clicked() && onSelect != nil {
		onSelect()
	}
}

// versionBadge 绘制版本行首的浅底圆角图标块。
func (s *State) versionBadge(c *ui.Context, icon *ui.SVG) {
	tk := lobetheme.TokensOf(c)
	ui.Row(c).Size(30, 30).Radius(9).Background(tk.PrimaryFillTertiary).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
		ui.Icon(c, icon).FontSize(15).TextColor(tk.Primary)
	})
}

// selectInstallVersion 选定游戏版本并进入安装配置阶段。
func (s *State) selectInstallVersion(v VersionOptionView) {
	s.Download = DownloadDraft{VersionID: v.ID, Isolated: s.Download.Isolated}
	s.installLoaderOpen = ""
	s.installNameEdited = false
	s.downloadConfiguring = true
	s.clearLoaderVersions()
	s.clearAddonFiles()
	s.installAddonOpen = ""
	s.refreshInstallDefaultName()
}

// backToInstallSelect 退出安装配置阶段，回到版本选择。
func (s *State) backToInstallSelect() {
	s.downloadConfiguring = false
	s.installLoaderOpen = ""
	s.installAddonOpen = ""
	s.clearLoaderVersions()
	s.clearAddonFiles()
}

// clearLoaderVersions 清空加载器版本列表及其异步状态。
func (s *State) clearLoaderVersions() {
	s.LoaderVersions = nil
	s.LoaderVersionsLoading = false
	s.LoaderVersionsErr = ""
	s.loaderVersionsFor = ""
}

// clearAddonFiles 清空附加组件文件列表及其异步状态。
func (s *State) clearAddonFiles() {
	s.addonFiles = nil
	s.addonFilesKey = ""
	s.addonFilesLoading = false
	s.addonFilesErr = ""
}

// resetInstallAddons 清空附加组件选择，让新的加载器组合重新自动选择。
func (s *State) resetInstallAddons() {
	s.Download.AddonFiles = nil
	s.Download.AddonOff = nil
	s.Download.AddonNames = nil
	s.installAddonOpen = ""
	s.clearAddonFiles()
}

// refreshInstallDefaultName 在用户未手改名称时，按版本与所选加载器生成默认实例名。
func (s *State) refreshInstallDefaultName() {
	if s.installNameEdited {
		return
	}
	name := s.uniqueInstallName(s.defaultInstallName())
	s.installAutoName = name
	s.Download.InstanceName = name
}

// defaultInstallName 按 PCL CE 的命名规则拼接实例名：版本号加各加载器后缀。
func (s *State) defaultInstallName() string {
	base := strings.TrimSpace(s.Download.VersionID)
	if base == "" {
		return ""
	}
	appendSuffix := func(kind, value string) {
		if strings.TrimSpace(value) == "" {
			return
		}
		switch kind {
		case "fabric":
			base += "-Fabric_" + strings.SplitN(value, "+", 2)[0]
		case "legacyfabric":
			base += "-LegacyFabric_" + value
		case "labymod":
			base += "-LabyMod_" + value
		case "forge":
			base += "-Forge_" + value
		case "neoforge":
			base += "-NeoForge_" + value
		case "liteloader":
			base += "-LiteLoader"
		case "optifine":
			display := strings.TrimPrefix(value, s.Download.VersionID+"-OptiFine_")
			display = strings.TrimPrefix(display, "OptiFine_")
			display = strings.ReplaceAll(display, " ", "_")
			base += "-OptiFine_" + display
		}
	}
	appendSuffix("fabric", s.mainLoaderVersion("fabric"))
	appendSuffix("legacyfabric", s.mainLoaderVersion("legacyfabric"))
	appendSuffix("labymod", s.mainLoaderVersion("labymod"))
	appendSuffix("forge", s.mainLoaderVersion("forge"))
	appendSuffix("neoforge", s.mainLoaderVersion("neoforge"))
	appendSuffix("liteloader", s.Download.LiteLoaderVersion)
	appendSuffix("optifine", s.Download.OptiFineVersion)
	return base
}

// mainLoaderVersion 返回主加载器选中版本；未选中该主加载器时为空。
func (s *State) mainLoaderVersion(kind string) string {
	if s.Download.LoaderID != kind {
		return ""
	}
	return s.Download.LoaderVersion
}

// uniqueInstallName 在默认名与现有实例重名时追加 (2)、(3)…，对齐 PCL CE。
func (s *State) uniqueInstallName(base string) string {
	if base == "" {
		return ""
	}
	taken := func(name string) bool {
		for _, inst := range s.Instances {
			if inst.Name == name {
				return true
			}
		}
		return false
	}
	if !taken(base) {
		return base
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s (%d)", base, i)
		if !taken(candidate) {
			return candidate
		}
	}
}

// viewInstallConfig 绘制安装配置阶段：实例信息、加载器/附加项卡片、兼容提示与开始下载。
func (s *State) viewInstallConfig(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	if s.Download.InstanceName != s.installAutoName {
		s.installNameEdited = true
	}
	if !s.installNameEdited && s.installAutoName == "" {
		s.refreshInstallDefaultName()
	}
	versionID := s.Download.VersionID
	uiCard(c, s.tr(i18n.DownloadInstallTitle), func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			if btn := uiTitleButton(c, lucide.ArrowLeft(), 30); btn.Clicked() {
				s.backToInstallSelect()
			}
			s.versionBadge(c, lucide.Package())
			ui.Column(c).Grow(1).Basis(0).Gap(0).Children(func() {
				ui.Text(c, versionID).FontSize(15).FontWeight(600).TextColor(tk.Text).SingleLine()
				ui.Text(c, s.tr(i18n.NavDownloadMinecraft)).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
			})
		})

		ui.Column(c).FillWidth().Gap(4).Children(func() {
			uiLabel(c, s.tr(i18n.DownloadInstanceName))
			field.Input(c, &s.Download.InstanceName, field.InputProps{Variant: field.InputFilled,
				Placeholder: s.tr(i18n.DownloadInstanceNamePlaceholder),
			})
			if err := instance.ValidateName(s.Download.InstanceName); err != nil {
				ui.Text(c, s.tr(i18n.DownloadInstanceNameInvalid)).FontSize(10.5).TextColor(tk.Error)
			}
		})

		if s.Commands.InstanceRoot != nil {
			root := s.Commands.InstanceRoot()
			if root != "" {
				location := strings.TrimSpace(s.Download.InstanceLocation)
				if location == "" {
					location = root
				}
				shown := location
				if name := strings.TrimSpace(s.Download.InstanceName); name != "" {
					shown = filepath.Join(location, name)
				}
				ui.Column(c).FillWidth().Gap(2).Children(func() {
					uiLabel(c, s.tr(i18n.DownloadInstanceLocation))
					uiValue(c, shown)
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					if s.Commands.SelectFolder != nil {
						if btn := uiButtonSecondary(c, s.tr(i18n.ActionChangeLocation)); btn.Clicked() {
							s.chooseInstanceLocation(&s.Download.InstanceLocation)
						}
					}
					if location != root {
						if btn := uiLinkButton(c, s.tr(i18n.ActionResetLocation)); btn.Clicked() {
							s.Download.InstanceLocation = ""
						}
					}
				})
				uiHint(c, s.tr(i18n.DownloadInstanceLocationHint))
			}
		}

		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			choice.Switch(c, &s.Download.Isolated, choice.SwitchProps{})
			uiLabel(c, s.tr(i18n.DownloadIsolation))
		})
		if s.Download.Isolated {
			uiHint(c, s.tr(i18n.DownloadIsolationHint))
		} else {
			ui.Text(c, s.tr(i18n.DownloadIsolationWarning)).FontSize(10.5).TextColor(ui.RGBA(217, 119, 6, 1))
		}

		uiLabel(c, s.tr(i18n.DownloadLoader))
		shown := 0
		for _, opt := range installLoaderOptions {
			if !loaderApplicable(opt.kind, versionID) {
				continue
			}
			shown++
			opt := opt
			s.installLoaderCard(c, opt)
			switch opt.kind {
			case "fabric":
				if s.Download.LoaderID == "fabric" {
					s.installAddonCard(c, "fabric-api")
				}
			case "legacyfabric":
				if s.Download.LoaderID == "legacyfabric" {
					s.installAddonCard(c, "legacy-fabric-api")
				}
			case "optifine":
				if s.Download.LoaderID == "fabric" && s.Download.OptiFineVersion != "" {
					s.installAddonCard(c, "optifabric")
				}
			}
		}
		if shown == 0 {
			uiHint(c, s.tr(i18n.DownloadLoaderUnsupported))
		}

		if s.Commands.CheckInstall != nil {
			check := s.Commands.CheckInstall(s.installRequest())
			if check.Conflict != "" {
				ui.Text(c, check.Conflict).FontSize(10.5).TextColor(tk.Error)
			}
			for _, code := range check.Warnings {
				if key := installWarningKey(code); key != "" {
					ui.Text(c, s.tr(key)).FontSize(10.5).TextColor(ui.RGBA(217, 119, 6, 1))
				}
			}
		}

		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(10).Children(func() {
			ui.Text(c, s.tr(i18n.DownloadStartHint)).FontSize(10.5).TextColor(tk.TextTertiary).Grow(1).Basis(0)
			start := uiButton(c, s.tr(i18n.DownloadStart), 32)
			if start.Clicked() {
				s.startInstallFromConfig()
			}
		})
	})
}

// startInstallFromConfig 校验表单后提交安装；冲突由后端规则拒绝，这里先拦截空值与明显无效名称。
func (s *State) startInstallFromConfig() {
	if err := instance.ValidateName(s.Download.InstanceName); err != nil {
		s.LastError = s.tr(i18n.DownloadInstanceNameInvalid)
		return
	}
	if s.Commands.CheckInstall != nil {
		check := s.Commands.CheckInstall(s.installRequest())
		if check.Conflict != "" {
			s.LastError = check.Conflict
			return
		}
	}
	s.installVersion()
}

// installRequest 把安装向导草稿组装成安装请求（含适用的附加组件选择）。
func (s *State) installRequest() InstallRequest {
	d := s.Download
	req := InstallRequest{
		InstanceName:             strings.TrimSpace(d.InstanceName),
		InstanceLocation:         strings.TrimSpace(d.InstanceLocation),
		VersionID:                strings.TrimSpace(d.VersionID),
		Isolated:                 d.Isolated,
		LoaderID:                 strings.TrimSpace(d.LoaderID),
		LoaderVersion:            strings.TrimSpace(d.LoaderVersion),
		OptiFineVersion:          strings.TrimSpace(d.OptiFineVersion),
		LiteLoaderVersion:        strings.TrimSpace(d.LiteLoaderVersion),
		OptiFineRequiredForge:    strings.TrimSpace(d.OptiFineRequiresForge),
		OptiFineRequiredNeoForge: strings.TrimSpace(d.OptiFineRequiresNeoForge),
	}
	add := func(kind string) {
		req.Addons = append(req.Addons, InstallAddonChoice{
			Kind: kind, FileID: s.Download.AddonFiles[kind], Disabled: s.Download.AddonOff[kind],
		})
	}
	if req.LoaderID == "fabric" {
		add("fabric-api")
		if req.OptiFineVersion != "" {
			add("optifabric")
		}
	}
	if req.LoaderID == "legacyfabric" {
		add("legacy-fabric-api")
	}
	return req
}

// installWarningKey 把兼容评估的警告代码映射为界面文案 key。
func installWarningKey(code string) i18n.Key {
	switch code {
	case "install.warning.fabric_api":
		return i18n.InstallWarningFabricAPI
	case "install.warning.legacy_fabric_api":
		return i18n.InstallWarningLegacyFabricAPI
	case "install.warning.optifabric":
		return i18n.InstallWarningOptiFabric
	case "install.warning.optifabric_old":
		return i18n.InstallWarningOptiFabricOld
	case "install.warning.legacy_optifabric":
		return i18n.InstallWarningLegacyOptiFabric
	case "install.warning.mod_optifine":
		return i18n.InstallWarningOptiFineMods
	}
	return ""
}

// installLoaderCard 绘制一张加载器卡片：点击展开版本列表，选中版本后收起。
func (s *State) installLoaderCard(c *ui.Context, opt installLoaderOption) {
	tk := lobetheme.TokensOf(c)
	selectedValue, selected := s.installLoaderSelected(opt.kind)
	open := s.installLoaderOpen == opt.kind && s.installAddonOpen == ""
	ui.Column(c).FillWidth().Background(tk.FillTertiary).Border(1, tk.BorderSecondary).Radius(14).Padding(4, 8).Gap(2).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Children(func() {
			header := ui.ButtonBase(c).Row().Grow(1).Basis(0).AlignItems(ui.Center).Gap(8).Padding(6, 6).Radius(10).Cursor(ui.CursorPointer)
			if header.Hovered() {
				header = header.Background(tk.FillSecondary)
			}
			header.Children(func() {
				ui.Icon(c, loaderIcon(opt.kind)).FontSize(15).TextColor(tk.Primary)
				ui.Text(c, s.tr(opt.label)).FontSize(13).FontWeight(600).TextColor(tk.Text).Shrink(0)
				status := s.tr(i18n.DownloadLoaderCanAdd)
				color := tk.TextTertiary
				if selected {
					status = selectedValue
					if status == "" {
						status = s.tr(i18n.DownloadLoaderCanAdd)
					}
					color = tk.Primary
				}
				ui.Text(c, status).FontSize(10.5).TextColor(color).Grow(1).Basis(0).SingleLine()
				chevron := lucide.ChevronRight()
				if open {
					chevron = lucide.ChevronUp()
				}
				ui.Icon(c, chevron).FontSize(14).TextColor(tk.TextTertiary)
			})
			if header.Clicked() {
				s.toggleInstallLoader(opt.kind)
			}
			if selected {
				if clear := uiTitleButton(c, lucide.X(), 26); clear.Clicked() {
					s.clearInstallLoader(opt.kind)
				}
			}
		})
		if open {
			s.installLoaderBody(c, opt)
		}
	})
}

// installLoaderSelected 返回某张加载器卡片当前选中的版本与是否已选。
func (s *State) installLoaderSelected(kind string) (string, bool) {
	switch kind {
	case "optifine":
		return s.Download.OptiFineVersion, s.Download.OptiFineVersion != ""
	case "liteloader":
		return s.Download.LiteLoaderVersion, s.Download.LiteLoaderVersion != ""
	default:
		if s.Download.LoaderID == kind && s.Download.LoaderVersion != "" {
			return s.Download.LoaderVersion, true
		}
		if s.Download.LoaderID == kind {
			return "", true
		}
		return "", false
	}
}

// installLoaderBody 绘制展开的加载器版本列表及加载/错误状态。
func (s *State) installLoaderBody(c *ui.Context, opt installLoaderOption) {
	tk := lobetheme.TokensOf(c)
	s.ensureLoaderVersions()
	key := s.loaderVersionsKey()
	ui.Column(c).FillWidth().Padding(2, 6).Gap(4).Children(func() {
		switch {
		case s.LoaderVersionsLoading && s.loaderVersionsFor == key:
			uiHint(c, s.tr(i18n.DownloadLoaderGetting))
		case s.LoaderVersionsErr != "":
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				uiHint(c, fmt.Sprintf(s.tr(i18n.DownloadLoaderVersionFailed), s.LoaderVersionsErr))
				if btn := uiLinkButton(c, s.tr(i18n.ActionRetry)); btn.Clicked() {
					s.retryLoaderVersions()
				}
			})
		case len(s.LoaderVersions) == 0:
			uiHint(c, s.tr(i18n.DownloadLoaderNoVersion))
		default:
			for _, lv := range s.LoaderVersions {
				lv := lv
				b := ui.ButtonBase(c).Row().FillWidth().AlignItems(ui.Center).Gap(8).Padding(5, 8).Radius(8).Cursor(ui.CursorPointer)
				if b.Hovered() {
					b = b.Background(tk.FillSecondary)
				}
				b.Children(func() {
					ui.Text(c, lv.Version).FontSize(12).TextColor(tk.Text).Grow(1).Basis(0).SingleLine()
					if lv.ReleaseType != "" {
						ui.Text(c, lv.ReleaseType).FontSize(10).TextColor(tk.TextTertiary).SingleLine()
					}
				})
				if b.Clicked() {
					s.chooseInstallLoaderVersion(opt.kind, lv)
				}
			}
		}
	})
}

// addonLabelKey 返回附加组件的中英文名称 key。
func addonLabelKey(kind string) i18n.Key {
	switch kind {
	case "fabric-api":
		return i18n.DownloadAddonFabricAPI
	case "legacy-fabric-api":
		return i18n.DownloadAddonLegacyFabricAPI
	default:
		return i18n.DownloadAddonOptiFabric
	}
}

// installAddonCard 绘制附加组件卡片：默认自动选最新兼容版，可展开自选或清除。
func (s *State) installAddonCard(c *ui.Context, kind string) {
	tk := lobetheme.TokensOf(c)
	disabled := s.Download.AddonOff[kind]
	fileID := s.Download.AddonFiles[kind]
	selected := !disabled
	open := s.installAddonOpen == kind
	ui.Column(c).FillWidth().Background(tk.FillTertiary).Border(1, tk.BorderSecondary).Radius(14).Padding(4, 8).Gap(2).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Children(func() {
			header := ui.ButtonBase(c).Row().Grow(1).Basis(0).AlignItems(ui.Center).Gap(8).Padding(6, 6).Radius(10).Cursor(ui.CursorPointer)
			if header.Hovered() {
				header = header.Background(tk.FillSecondary)
			}
			header.Children(func() {
				ui.Icon(c, lucide.Puzzle()).FontSize(15).TextColor(tk.Primary)
				ui.Text(c, s.tr(addonLabelKey(kind))).FontSize(13).FontWeight(600).TextColor(tk.Text).Shrink(0)
				status := s.tr(i18n.DownloadAddonNone)
				color := tk.TextTertiary
				if selected {
					status = s.tr(i18n.DownloadAddonAuto)
					if fileID != "" {
						if name := s.Download.AddonNames[kind]; name != "" {
							status = name
						} else {
							status = fileID
						}
					}
					color = tk.Primary
				}
				ui.Text(c, status).FontSize(10.5).TextColor(color).Grow(1).Basis(0).SingleLine()
				chevron := lucide.ChevronRight()
				if open {
					chevron = lucide.ChevronUp()
				}
				ui.Icon(c, chevron).FontSize(14).TextColor(tk.TextTertiary)
			})
			if header.Clicked() {
				s.toggleInstallAddon(kind)
			}
			if selected {
				if clear := uiTitleButton(c, lucide.X(), 26); clear.Clicked() {
					s.clearInstallAddon(kind)
				}
			}
		})
		if open {
			s.installAddonBody(c, kind)
		}
	})
}

// installAddonBody 绘制附加组件可选文件列表及加载/错误状态。
func (s *State) installAddonBody(c *ui.Context, kind string) {
	tk := lobetheme.TokensOf(c)
	s.ensureAddonFiles()
	key := s.addonFilesKeyFor(kind)
	ui.Column(c).FillWidth().Padding(2, 6).Gap(4).Children(func() {
		switch {
		case s.addonFilesLoading && s.addonFilesKey == key:
			uiHint(c, s.tr(i18n.DownloadLoaderGetting))
		case s.addonFilesErr != "":
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				uiHint(c, fmt.Sprintf(s.tr(i18n.DownloadAddonFilesFailed), s.addonFilesErr))
				if btn := uiLinkButton(c, s.tr(i18n.ActionRetry)); btn.Clicked() {
					s.retryAddonFiles()
				}
			})
		case len(s.addonFiles) == 0:
			uiHint(c, s.tr(i18n.DownloadLoaderNoVersion))
		default:
			for _, file := range s.addonFiles {
				file := file
				b := ui.ButtonBase(c).Row().FillWidth().AlignItems(ui.Center).Gap(8).Padding(5, 8).Radius(8).Cursor(ui.CursorPointer)
				if b.Hovered() {
					b = b.Background(tk.FillSecondary)
				}
				b.Children(func() {
					ui.Text(c, file.Name).FontSize(12).TextColor(tk.Text).Grow(1).Basis(0).SingleLine()
					if file.ReleaseType != "" {
						ui.Text(c, file.ReleaseType).FontSize(10).TextColor(tk.TextTertiary).SingleLine()
					}
				})
				if b.Clicked() {
					s.chooseInstallAddon(kind, file)
				}
			}
		}
	})
}

// toggleInstallLoader 展开或收起加载器卡片；展开其他卡片会清空当前加载器选择。
func (s *State) toggleInstallLoader(kind string) {
	if s.installLoaderOpen == kind && s.installAddonOpen == "" {
		s.installLoaderOpen = ""
		s.clearLoaderVersions()
		return
	}
	s.installAddonOpen = ""
	s.clearAddonFiles()
	s.installLoaderOpen = kind
	switch kind {
	case "optifine":
		if s.Download.OptiFineVersion != "" {
			s.Download.OptiFineVersion = ""
			s.Download.OptiFineRequiresForge = ""
			s.Download.OptiFineRequiresNeoForge = ""
			delete(s.Download.AddonFiles, "optifabric")
			delete(s.Download.AddonOff, "optifabric")
			if !s.installNameEdited {
				s.refreshInstallDefaultName()
			}
		}
	case "liteloader":
		if s.Download.LiteLoaderVersion != "" {
			s.Download.LiteLoaderVersion = ""
			if !s.installNameEdited {
				s.refreshInstallDefaultName()
			}
		}
	default:
		if s.Download.LoaderID != "" {
			s.Download.LoaderID = ""
			s.Download.LoaderVersion = ""
			s.resetInstallAddons()
			if !s.installNameEdited {
				s.refreshInstallDefaultName()
			}
		}
	}
	s.clearLoaderVersions()
	s.ensureLoaderVersions()
}

// toggleInstallAddon 展开或收起附加组件卡片，并加载其文件列表。
func (s *State) toggleInstallAddon(kind string) {
	if s.installAddonOpen == kind {
		s.installAddonOpen = ""
		return
	}
	s.installAddonOpen = kind
	s.installLoaderOpen = ""
	s.clearLoaderVersions()
	s.ensureAddonFiles()
}

// chooseInstallLoaderVersion 选定加载器版本，收起卡片并更新默认实例名。
func (s *State) chooseInstallLoaderVersion(kind string, lv LoaderVersionView) {
	switch kind {
	case "optifine":
		s.Download.OptiFineVersion = lv.Version
		s.Download.OptiFineRequiresForge = lv.RequiredForgeVersion
		s.Download.OptiFineRequiresNeoForge = lv.RequiredNeoForgeVersion
		delete(s.Download.AddonFiles, "optifabric")
		delete(s.Download.AddonOff, "optifabric")
	case "liteloader":
		s.Download.LiteLoaderVersion = lv.Version
	default:
		if s.Download.LoaderID != kind {
			s.resetInstallAddons()
		}
		s.Download.LoaderID = kind
		s.Download.LoaderVersion = lv.Version
	}
	s.installLoaderOpen = ""
	s.clearLoaderVersions()
	s.refreshInstallDefaultName()
}

// chooseInstallAddon 选定附加组件文件，收起卡片。
func (s *State) chooseInstallAddon(kind string, file InstallAddonFileView) {
	if s.Download.AddonFiles == nil {
		s.Download.AddonFiles = map[string]string{}
	}
	if s.Download.AddonNames == nil {
		s.Download.AddonNames = map[string]string{}
	}
	if s.Download.AddonOff == nil {
		s.Download.AddonOff = map[string]bool{}
	}
	s.Download.AddonFiles[kind] = file.ID
	s.Download.AddonNames[kind] = file.Name
	s.Download.AddonOff[kind] = false
	s.installAddonOpen = ""
}

// clearInstallAddon 清除选定文件；对默认自动选择的组件则关闭自动安装。
func (s *State) clearInstallAddon(kind string) {
	if s.Download.AddonFiles != nil {
		delete(s.Download.AddonFiles, kind)
	}
	if s.Download.AddonNames != nil {
		delete(s.Download.AddonNames, kind)
	}
	if s.Download.AddonOff == nil {
		s.Download.AddonOff = map[string]bool{}
	}
	s.Download.AddonOff[kind] = true
	if s.installAddonOpen == kind {
		s.installAddonOpen = ""
	}
}

// clearInstallLoader 清除已选加载器。
func (s *State) clearInstallLoader(kind string) {
	switch kind {
	case "optifine":
		s.Download.OptiFineVersion = ""
		s.Download.OptiFineRequiresForge = ""
		s.Download.OptiFineRequiresNeoForge = ""
		if s.Download.AddonFiles != nil {
			delete(s.Download.AddonFiles, "optifabric")
		}
		if s.Download.AddonOff != nil {
			delete(s.Download.AddonOff, "optifabric")
		}
	case "liteloader":
		s.Download.LiteLoaderVersion = ""
	default:
		if s.Download.LoaderID == kind {
			s.Download.LoaderID = ""
			s.Download.LoaderVersion = ""
		}
		s.resetInstallAddons()
	}
	if s.installLoaderOpen == kind {
		s.installLoaderOpen = ""
	}
	s.clearLoaderVersions()
	s.refreshInstallDefaultName()
}

// loaderApplicable 按游戏版本判断是否展示该加载器卡片，沿用 PCL CE 的适用范围。
func loaderApplicable(kind, gameVersion string) bool {
	if gameVersion == "" {
		return false
	}
	numeric := isNumericGameVersion(gameVersion)
	switch kind {
	case "forge":
		return numeric && compareGameVersion(gameVersion, "1.1") >= 0
	case "neoforge":
		return numeric && compareGameVersion(gameVersion, "1.20.1") >= 0
	case "fabric":
		if !numeric {
			return true
		}
		return compareGameVersion(gameVersion, "1.14") >= 0
	case "legacyfabric":
		return numeric && compareGameVersion(gameVersion, "1.14") < 0 && compareGameVersion(gameVersion, "1.6") >= 0
	case "optifine":
		return numeric && compareGameVersion(gameVersion, "1.7.2") >= 0
	case "liteloader":
		return numeric && compareGameVersion(gameVersion, "1.5.2") >= 0 && compareGameVersion(gameVersion, "1.12.2") <= 0
	case "labymod":
		return numeric && compareGameVersion(gameVersion, "1.8.9") >= 0
	}
	return false
}

// isNumericGameVersion 判断版本号是否为常规数字版本（如 1.20.4），不含快照与旧测试版。
func isNumericGameVersion(v string) bool {
	if v == "" || strings.ContainsAny(v, "wW") {
		return false
	}
	parts := strings.Split(v, ".")
	for _, part := range parts {
		if part == "" {
			return false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

// compareGameVersion 比较两个数字版本号；不能解析时返回 0。
func compareGameVersion(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		x, y := 0, 0
		if i < len(pa) {
			x = atoiSafe(pa[i])
		}
		if i < len(pb) {
			y = atoiSafe(pb[i])
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	return 0
}

// atoiSafe 解析非负整数；无效返回 0。
func atoiSafe(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// loaderIcon 返回加载器卡片图标。
func loaderIcon(kind string) *ui.SVG {
	switch kind {
	case "forge":
		return lucide.Anvil()
	case "neoforge":
		return lucide.Cat()
	case "fabric", "legacyfabric":
		return lucide.Scroll()
	case "optifine":
		return lucide.Gauge()
	case "liteloader":
		return lucide.Egg()
	case "labymod":
		return lucide.Box()
	default:
		return lucide.Package()
	}
}
