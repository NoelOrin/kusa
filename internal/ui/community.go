package ui

import (
	"context"
	"net/url"
	"sort"
	"strings"

	"github.com/lobehub/lobe-mygo/pkg/field"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// compTagDef 是跨资源站的分类标签定义：Modrinth 用 slug，CurseForge 用分类名。
type compTagDef struct {
	id         string
	label      i18n.Key
	curseForge string
}

var compTagDefs = map[string]compTagDef{
	"adventure":      {"adventure", i18n.CompTagAdventure, "Adventure"},
	"optimization":   {"optimization", i18n.CompTagOptimization, "Optimization"},
	"utility":        {"utility", i18n.CompTagUtility, "Utility"},
	"magic":          {"magic", i18n.CompTagMagic, "Magic"},
	"technology":     {"technology", i18n.CompTagTechnology, "Technology"},
	"combat":         {"combat", i18n.CompTagCombat, "Combat"},
	"decoration":     {"decoration", i18n.CompTagDecoration, "Decoration"},
	"storage":        {"storage", i18n.CompTagStorage, "Storage"},
	"transportation": {"transportation", i18n.CompTagTransportation, "Transportation"},
	"worldgen":       {"worldgen", i18n.CompTagWorldGen, "World Gen"},
	"library":        {"library", i18n.CompTagLibrary, "Library"},
	"realistic":      {"realistic", i18n.CompTagRealistic, "Realistic"},
	"cartoon":        {"cartoon", i18n.CompTagCartoon, "Cartoon"},
	"medieval":       {"medieval", i18n.CompTagMedieval, "Medieval"},
	"modern":         {"modern", i18n.CompTagModern, "Modern"},
}

// compTagOrder 是各资源类型展示的标签顺序，与 PCL CE 的分类标签筛选对应。
var compTagOrder = map[string][]string{
	"mod":          {"adventure", "optimization", "utility", "magic", "technology", "combat", "decoration", "storage", "transportation", "worldgen", "library"},
	"modpack":      {"adventure", "technology", "magic", "combat", "decoration", "storage", "worldgen", "optimization"},
	"resourcepack": {"realistic", "cartoon", "medieval", "modern", "decoration"},
	"shader":       {"realistic", "cartoon", "modern", "decoration"},
	"datapack":     {"utility", "technology", "magic", "worldgen"},
}

// compSelectedCategories 把当前标签与来源转换成检索使用的分类值。
func (s *State) compSelectedCategories(projectType string) []string {
	if s.CompTag == "" {
		return nil
	}
	def, ok := compTagDefs[s.CompTag]
	if !ok {
		return nil
	}
	if s.CompSource == "curseforge" {
		return []string{def.curseForge}
	}
	return []string{def.id}
}

// chooseInstanceLocation 弹出文件夹选择并把结果写入指定草稿字段。
func (s *State) chooseInstanceLocation(target *string) {
	if target == nil {
		return
	}
	if s.Commands.SelectFolder == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	s.invoke(func(ctx context.Context) error {
		dir, err := s.Commands.SelectFolder(ctx)
		if err != nil {
			return err
		}
		if strings.TrimSpace(dir) != "" {
			*target = dir
		}
		return nil
	})
}

// instanceLoaderID 从实例版本 id 推断依赖解析使用的加载器标识。
func instanceLoaderID(versionID string) string {
	lower := strings.ToLower(versionID)
	switch {
	case strings.Contains(lower, "neoforge"):
		return "neoforge"
	case strings.Contains(lower, "legacyfabric") || strings.Contains(lower, "legacy-fabric"):
		return "fabric"
	case strings.Contains(lower, "fabric"):
		return "fabric"
	case strings.Contains(lower, "forge"):
		return "forge"
	case strings.Contains(lower, "quilt"):
		return "quilt"
	case strings.Contains(lower, "labymod"):
		return "fabric"
	}
	return ""
}

// openCompDetail 打开资源详情页并异步加载项目与文件列表。
func (s *State) openCompDetail(source, projectID string) {
	s.CompDetailSource = source
	s.CompDetailID = projectID
	s.CompDetail = CompProjectView{Source: source, ID: projectID}
	s.CompDetailLoading = true
	s.CompDetailErr = ""
	s.CompDetailVersionFilter = ""
	s.CompDetailLoaderFilter = ""
	s.CompFiles = nil
	s.CompFilesProject = ""
	s.CompFilesSource = ""
	s.CompFilesLoading = false
	if s.Commands.CompProject == nil {
		s.CompDetailLoading = false
		s.CompDetailErr = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	var project CompProjectView
	s.spawn(func(ctx context.Context) error {
		var err error
		project, err = s.Commands.CompProject(ctx, source, projectID)
		return err
	}, func(err error) {
		if s.CompDetailSource != source || s.CompDetailID != projectID {
			return
		}
		s.CompDetailLoading = false
		if err != nil {
			s.CompDetailErr = err.Error()
			return
		}
		s.CompDetail = project
		s.loadCompFiles(source, projectID)
	})
}

// closeCompDetail 关闭资源详情页回到检索列表。
func (s *State) closeCompDetail() {
	s.CompDetailSource = ""
	s.CompDetailID = ""
	s.CompDetail = CompProjectView{}
	s.CompDetailLoading = false
	s.CompDetailErr = ""
	s.CompDetailVersionFilter = ""
	s.CompDetailLoaderFilter = ""
	s.CompFiles = nil
	s.CompFilesProject = ""
	s.CompFilesSource = ""
	s.CompFilesLoading = false
}

// compDetailFilteredFiles 按详情页选择的游戏版本与加载器过滤文件。
func (s *State) compDetailFilteredFiles() []CompFileView {
	if s.CompFilesProject != s.CompDetailID || s.CompFilesSource != s.CompDetailSource {
		return nil
	}
	var out []CompFileView
	for _, file := range s.CompFiles {
		if s.CompDetailVersionFilter != "" && !containsString(file.GameVersions, s.CompDetailVersionFilter) {
			continue
		}
		if s.CompDetailLoaderFilter != "" && !containsStringFold(file.Loaders, s.CompDetailLoaderFilter) {
			continue
		}
		out = append(out, file)
	}
	return out
}

// compDetailVersions / compDetailLoaders 返回详情页文件的筛选选项。
func (s *State) compDetailVersions() []string {
	seen := map[string]bool{}
	for _, file := range s.CompFiles {
		for _, v := range file.GameVersions {
			seen[v] = true
		}
	}
	out := make([]string, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func (s *State) compDetailLoaders() []string {
	seen := map[string]bool{}
	for _, file := range s.CompFiles {
		for _, l := range file.Loaders {
			if l != "" {
				seen[strings.ToLower(l)] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for l := range seen {
		out = append(out, l)
	}
	sort.Strings(out)
	return out
}

func containsString(values []string, target string) bool {
	for _, v := range values {
		if v == target {
			return true
		}
	}
	return false
}

func containsStringFold(values []string, target string) bool {
	for _, v := range values {
		if strings.EqualFold(v, target) {
			return true
		}
	}
	return false
}

// saveCompFile 另存资源项目文件。
func (s *State) saveCompFile(file CompFileView, projectType string) {
	projectID := s.CompFilesProject
	if projectID == "" {
		projectID = s.CompDetailID
	}
	s.spawn(func(ctx context.Context) error {
		if s.Commands.SaveCompFile == nil {
			return errActionUnavailable
		}
		return s.Commands.SaveCompFile(ctx, file.Source, projectType, projectID, file.ID)
	}, nil)
}

// openCompProjectPage 打开资源项目网页。
func (s *State) openCompProjectPage(p CompProjectView, projectType string) {
	if p.Source == "curseforge" {
		segment := map[string]string{
			"mod": "mc-mods", "modpack": "modpacks", "resourcepack": "texture-packs",
			"shader": "shaders", "datapack": "data-packs", "world": "worlds",
		}[projectType]
		if segment == "" {
			segment = "mc-mods"
		}
		key := p.Slug
		if key == "" {
			key = p.ID
		}
		s.openURL("https://www.curseforge.com/minecraft/" + segment + "/" + url.PathEscape(key))
		return
	}
	key := p.Slug
	if key == "" {
		key = p.ID
	}
	s.openURL("https://modrinth.com/project/" + url.PathEscape(key))
}

// loadCompFavoriteGroups 加载收藏分组列表。
func (s *State) loadCompFavoriteGroups() {
	if s.compFavoriteGroupsLoaded || s.Commands.CompFavoriteGroups == nil {
		return
	}
	s.compFavoriteGroupsLoaded = true
	s.spawn(func(ctx context.Context) error {
		groups, err := s.Commands.CompFavoriteGroups(ctx)
		if err != nil {
			return err
		}
		s.CompFavoriteGroups = groups
		return nil
	}, nil)
}

// favoriteGroupOptions 返回收藏分组下拉选项（默认分组 + 命名分组）。
func (s *State) favoriteGroupOptions() []field.SelectOption {
	options := []field.SelectOption{{Value: "", Label: s.tr(i18n.CompFavoriteDefaultGroup)}}
	for _, group := range s.CompFavoriteGroups {
		options = append(options, field.SelectOption{Value: group, Label: group})
	}
	return options
}

// createCompFavoriteGroup 创建收藏分组。
func (s *State) createCompFavoriteGroup() {
	name := strings.TrimSpace(s.CompFavoriteDraft)
	if name == "" {
		return
	}
	s.invoke(func(ctx context.Context) error {
		if s.Commands.CreateCompFavoriteGroup == nil {
			return errActionUnavailable
		}
		if err := s.Commands.CreateCompFavoriteGroup(ctx, name); err != nil {
			return err
		}
		s.CompFavoriteDraft = ""
		s.compFavoriteGroupsLoaded = false
		s.loadCompFavoriteGroups()
		return nil
	})
}

// deleteCompFavoriteGroup 删除当前选中的收藏分组。
func (s *State) deleteCompFavoriteGroup() {
	name := s.CompFavoriteGroup
	if name == "" {
		return
	}
	s.invoke(func(ctx context.Context) error {
		if s.Commands.DeleteCompFavoriteGroup == nil {
			return errActionUnavailable
		}
		if err := s.Commands.DeleteCompFavoriteGroup(ctx, name); err != nil {
			return err
		}
		s.CompFavoriteGroup = ""
		s.compFavoriteGroupsLoaded = false
		s.compFavoritesLoaded = false
		return nil
	})
}

// renameCompFavoriteGroup 重命名当前选中的收藏分组。
func (s *State) renameCompFavoriteGroup() {
	oldName := s.CompFavoriteGroup
	newName := strings.TrimSpace(s.CompFavoriteRenameDraft)
	if oldName == "" || newName == "" {
		return
	}
	s.invoke(func(ctx context.Context) error {
		if s.Commands.RenameCompFavoriteGroup == nil {
			return errActionUnavailable
		}
		if err := s.Commands.RenameCompFavoriteGroup(ctx, oldName, newName); err != nil {
			return err
		}
		s.CompFavoriteGroup = newName
		s.CompFavoriteRenameDraft = ""
		s.compFavoriteGroupsLoaded = false
		s.compFavoritesLoaded = false
		return nil
	})
}

// moveCompFavorite 把第 i 个收藏移动到下拉框所选分组。
func (s *State) moveCompFavorite(i int) {
	if i < 0 || i >= len(s.CompFavorites) || i >= len(s.CompFavoriteMoveTargets) {
		return
	}
	target := s.CompFavoriteMoveTargets[i]
	fav := s.CompFavorites[i]
	if target == fav.Group {
		return
	}
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SetCompFavoriteGroup == nil {
			return errActionUnavailable
		}
		if err := s.Commands.SetCompFavoriteGroup(ctx, fav.Source, fav.ID, target); err != nil {
			return err
		}
		s.CompFavorites[i].Group = target
		return nil
	})
}

// checkModUpdates 检查当前选中实例的模组更新。
func (s *State) checkModUpdates() {
	instance := s.SelectedInstance
	if instance == "" || s.modUpdatesLoading {
		return
	}
	if s.Commands.CheckModUpdates == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	s.modUpdatesLoading = true
	s.modUpdatesErr = ""
	s.modUpdatesFor = instance
	s.ModUpdates = nil
	var updates []ModUpdateView
	s.spawn(func(ctx context.Context) error {
		var err error
		updates, err = s.Commands.CheckModUpdates(ctx, instance)
		return err
	}, func(err error) {
		s.modUpdatesLoading = false
		if err != nil {
			s.modUpdatesErr = err.Error()
			return
		}
		s.ModUpdates = updates
	})
}

// modUpdateFor 返回指定模组文件的更新检查结果。
func (s *State) modUpdateFor(fileName string) (ModUpdateView, bool) {
	for _, update := range s.ModUpdates {
		if update.FileName == fileName {
			return update, true
		}
	}
	return ModUpdateView{}, false
}

// updateCompMod 把模组更新到检查到的新版本文件。
func (s *State) updateCompMod(update ModUpdateView) {
	instance := s.SelectedInstance
	if instance == "" || !update.HasUpdate {
		return
	}
	s.spawn(func(ctx context.Context) error {
		if s.Commands.UpdateCompMod == nil {
			return errActionUnavailable
		}
		return s.Commands.UpdateCompMod(ctx, instance, update.FileName, update.Source, update.ProjectID, update.LatestFileID)
	}, func(err error) {
		if err != nil {
			return
		}
		for i := range s.ModUpdates {
			if s.ModUpdates[i].FileName == update.FileName {
				s.ModUpdates[i].HasUpdate = false
				s.ModUpdates[i].InstalledVersion = update.LatestVersion
			}
		}
		s.instanceModsFor = ""
		s.loadInstanceMods()
	})
}
