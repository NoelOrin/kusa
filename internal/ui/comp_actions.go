package ui

import (
	"context"
	"strings"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// compProjectType 把下载子页映射为资源项目类型。
func compProjectType(p Page) (string, bool) {
	switch p {
	case PageDownloadMod:
		return "mod", true
	case PageDownloadModpack:
		return "modpack", true
	case PageDownloadResourcePack:
		return "resourcepack", true
	case PageDownloadShader:
		return "shader", true
	case PageDownloadDataPack:
		return "datapack", true
	case PageDownloadWorld:
		return "world", true
	default:
		return "", false
	}
}

// compPageSize 是资源检索固定页大小。
const compPageSize = 20

// searchComp 按当前下载页类型异步检索资源项目。
func (s *State) searchComp() {
	projectType, ok := compProjectType(s.Page)
	if !ok {
		return
	}
	if s.CompSearching {
		return
	}
	if s.Commands.SearchComp == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	source := strings.TrimSpace(s.CompSource)
	if source == "" {
		source = "modrinth"
	}
	if source == "modrinth" && projectType == "world" {
		// Modrinth 没有世界存档类型，世界下载自动回退到 CurseForge。
		source = "curseforge"
		s.CompSource = source
	}
	sort := strings.TrimSpace(s.CompSort)
	if sort == "" {
		sort = "relevance"
	}
	page := s.CompPage
	if page < 1 {
		page = 1
	}
	q := CompQuery{
		Source: source, ProjectType: projectType,
		Search: strings.TrimSpace(s.CompSearch), GameVersion: strings.TrimSpace(s.CompVersion),
		Loader:     strings.TrimSpace(s.CompLoader),
		Categories: s.compSelectedCategories(),
		Sort:       sort, Page: page, PageSize: compPageSize,
	}
	s.CompSearching = true
	var projects []CompProjectView
	var total int
	s.spawn(func(ctx context.Context) error {
		var err error
		projects, total, err = s.Commands.SearchComp(ctx, q)
		return err
	}, func(err error) {
		s.CompSearching = false
		if err != nil {
			if s.CompResultPage > 0 {
				s.CompPage = s.CompResultPage
			}
			return
		}
		s.CompResults = projects
		s.CompTotal = total
		s.CompResultsPage = s.Page
		s.CompPage = page
		s.CompResultPage = page
		s.CompFiles = nil
		s.CompFilesProject = ""
	})
}

// compTotalPages 返回当前检索结果的总页数，至少为 1。
func (s *State) compTotalPages() int {
	if s.CompTotal <= 0 {
		return 1
	}
	return (s.CompTotal + compPageSize - 1) / compPageSize
}

// compPrevPage 切换到上一页并重新检索，保留当前结果直到新结果返回。
func (s *State) compPrevPage() {
	if s.CompSearching || s.CompPage <= 1 {
		return
	}
	s.CompPage--
	s.searchComp()
}

// compNextPage 切换到下一页并重新检索，保留当前结果直到新结果返回。
func (s *State) compNextPage() {
	if s.CompSearching || s.CompPage >= s.compTotalPages() {
		return
	}
	s.CompPage++
	s.searchComp()
}

// ensureMinecraftVersions 首次需要时异步加载游戏版本清单。
func (s *State) ensureMinecraftVersions() {
	if s.Commands.ListVersions == nil {
		return
	}
	if s.versionsLoaded || s.VersionsLoading || s.VersionsErr != "" {
		return
	}
	s.VersionsLoading = true
	var list []VersionOptionView
	s.spawn(func(ctx context.Context) error {
		var err error
		list, err = s.Commands.ListVersions(ctx)
		return err
	}, func(err error) {
		s.VersionsLoading = false
		if err != nil {
			s.VersionsErr = err.Error()
			return
		}
		s.VersionsErr = ""
		s.MinecraftVersions = list
		s.versionsLoaded = true
	})
}

// retryMinecraftVersions 在加载失败后重试加载版本清单。
func (s *State) retryMinecraftVersions() {
	if s.VersionsLoading {
		return
	}
	s.VersionsErr = ""
	s.ensureMinecraftVersions()
}

// loaderVersionsKey 返回当前安装草稿需要的加载器版本请求键；空表示不需要加载。
func (s *State) loaderVersionsKey() string {
	if s.Page != PageDownloadInstall {
		return ""
	}
	loaderID := strings.TrimSpace(s.installLoaderOpen)
	if loaderID == "" || loaderID == "vanilla" {
		return ""
	}
	version := strings.TrimSpace(s.Download.VersionID)
	if version == "" {
		return ""
	}
	return loaderID + "@" + version
}

// ensureLoaderVersions 按当前加载器与游戏版本异步加载加载器版本列表。
func (s *State) ensureLoaderVersions() {
	if s.Commands.ListLoaderVersions == nil {
		return
	}
	key := s.loaderVersionsKey()
	if key == "" || key == s.loaderVersionsFor {
		return
	}
	s.loaderVersionsFor = key
	s.LoaderVersionsLoading = true
	s.LoaderVersionsErr = ""
	s.LoaderVersions = nil
	loaderID, gameVersion, _ := strings.Cut(key, "@")
	var list []LoaderVersionView
	s.spawn(func(ctx context.Context) error {
		var err error
		list, err = s.Commands.ListLoaderVersions(ctx, loaderID, gameVersion)
		return err
	}, func(err error) {
		if s.loaderVersionsFor != key {
			return
		}
		s.LoaderVersionsLoading = false
		if err != nil {
			s.LoaderVersionsErr = err.Error()
			return
		}
		s.LoaderVersionsErr = ""
		s.LoaderVersions = list
	})
}

// retryLoaderVersions 在加载失败后重试加载加载器版本。
func (s *State) retryLoaderVersions() {
	if s.LoaderVersionsLoading {
		return
	}
	s.loaderVersionsFor = ""
	s.ensureLoaderVersions()
}

// addonFilesKeyFor 返回附加组件文件列表的请求键。
func (s *State) addonFilesKeyFor(kind string) string {
	return kind + "@" + strings.TrimSpace(s.Download.VersionID)
}

// ensureAddonFiles 首次展开附加组件卡片时异步加载其可选文件。
func (s *State) ensureAddonFiles() {
	if s.installAddonOpen == "" || s.Commands.ListInstallAddonFiles == nil {
		return
	}
	key := s.addonFilesKeyFor(s.installAddonOpen)
	if s.addonFilesKey == key || s.addonFilesLoading || s.addonFilesErr != "" {
		return
	}
	kind, gameVersion := s.installAddonOpen, strings.TrimSpace(s.Download.VersionID)
	s.addonFilesKey = key
	s.addonFilesLoading = true
	s.addonFilesErr = ""
	s.addonFiles = nil
	var files []InstallAddonFileView
	s.spawn(func(ctx context.Context) error {
		var err error
		files, err = s.Commands.ListInstallAddonFiles(ctx, kind, gameVersion)
		return err
	}, func(err error) {
		if s.addonFilesKey != key {
			return
		}
		s.addonFilesLoading = false
		if err != nil {
			s.addonFilesErr = err.Error()
			return
		}
		s.addonFiles = files
	})
}

// retryAddonFiles 在附加组件文件加载失败后重试。
func (s *State) retryAddonFiles() {
	if s.addonFilesLoading {
		return
	}
	s.addonFilesKey = ""
	s.addonFilesErr = ""
	s.ensureAddonFiles()
}

// loadCompFiles 加载选中项目的文件列表。
func (s *State) loadCompFiles(source, projectID string) {
	if s.Commands.CompFiles == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	if s.CompFilesLoading {
		return
	}
	s.CompFilesLoading = true
	var files []CompFileView
	s.spawn(func(ctx context.Context) error {
		var err error
		files, err = s.Commands.CompFiles(ctx, source, projectID)
		return err
	}, func(err error) {
		s.CompFilesLoading = false
		if err != nil {
			return
		}
		s.CompFiles = files
		s.CompFilesProject = projectID
		s.CompFilesSource = source
	})
}

// loadCompFavorites 加载收藏列表。
func (s *State) loadCompFavorites() {
	if s.compFavoritesLoading {
		return
	}
	s.compFavoritesLoading = true
	var favs []CompProjectView
	s.spawn(func(ctx context.Context) error {
		var err error
		favs, err = s.Commands.CompFavorites(ctx)
		return err
	}, func(err error) {
		s.compFavoritesLoading = false
		if err != nil {
			return
		}
		s.CompFavorites = favs
		targets := make([]string, len(favs))
		for i := range favs {
			targets[i] = favs[i].Group
		}
		s.CompFavoriteMoveTargets = targets
		s.compFavoritesLoaded = true
	})
}

// toggleCompFavorite 切换资源项目收藏状态。
func (s *State) toggleCompFavorite(p CompProjectView, on bool) {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.ToggleCompFavorite == nil {
			return errActionUnavailable
		}
		if err := s.Commands.ToggleCompFavorite(ctx, p.Source, p.ID, p.Title, p.Summary, on); err != nil {
			return err
		}
		for i := range s.CompResults {
			if s.CompResults[i].Source == p.Source && s.CompResults[i].ID == p.ID {
				s.CompResults[i].Favorite = on
			}
		}
		s.compFavoritesLoaded = false
		return nil
	})
}

// installComp 下载资源文件（含必需依赖）到当前实例，或导入整合包。
func (s *State) installComp(file CompFileView, projectType string) {
	if s.Commands.InstallComp == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	target := s.SelectedInstance
	world := strings.TrimSpace(s.CompTargetWorld)
	if projectType == "datapack" && world == "" {
		s.LastError = s.tr(i18n.CompDataPackNeedWorld)
		return
	}
	gameVersion := ""
	loader := ""
	if inst, ok := s.selectedInstanceView(); ok {
		gameVersion = inst.GameVersion
		if gameVersion == "" {
			gameVersion = inst.VersionID
		}
		loader = inst.LoaderID
	}
	s.spawn(func(ctx context.Context) error {
		if s.Commands.InstallComp == nil {
			return errActionUnavailable
		}
		return s.Commands.InstallComp(ctx, CompInstallRequest{
			Source: file.Source, ProjectType: projectType, ProjectID: s.CompFilesProject, FileID: file.ID,
			Instance: target, GameVersion: gameVersion, Loader: loader, TargetWorld: world,
		})
	}, func(err error) {
		if err != nil {
			return
		}
		s.refreshInstancesNow()
		if s.InstanceSettingsDraft.Name == target {
			s.instanceModsFor = ""
			s.loadInstanceMods()
		}
	})
}
