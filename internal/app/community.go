package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/mc/comp"
	"github.com/NoelOrin/kusa/internal/mc/instance"
	"github.com/NoelOrin/kusa/internal/mc/loader"
	"github.com/NoelOrin/kusa/internal/mc/version"
	"github.com/NoelOrin/kusa/internal/net"
	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/ui"
)

// releaseTypeLabel 把文件发布通道转成界面标签。
func releaseTypeLabel(t comp.ReleaseType) string {
	switch t {
	case comp.Release:
		return "release"
	case comp.Beta:
		return "beta"
	case comp.Alpha:
		return "alpha"
	default:
		return ""
	}
}

// cmdCompProject 返回资源项目详情并标记是否已收藏与所在分组。
func (a *App) cmdCompProject(ctx context.Context, source, projectID string) (ui.CompProjectView, error) {
	if a.comp == nil {
		return ui.CompProjectView{}, fmt.Errorf("app: 尚未启动")
	}
	src := comp.Source(source)
	if !src.Valid() {
		return ui.CompProjectView{}, fmt.Errorf("app: 未知资源源 %q", source)
	}
	project, err := a.comp.Project(ctx, src, projectID)
	if err != nil {
		return ui.CompProjectView{}, err
	}
	view := compProjectView(project, false)
	if favs, favErr := a.comp.Favorites(ctx); favErr == nil {
		for _, fav := range favs {
			if fav.Source == src && fav.ProjectID == projectID {
				view.Favorite = true
				view.Group = fav.Group
				break
			}
		}
	}
	return view, nil
}

// cmdSaveCompFile 弹窗选择位置并另存资源文件。
func (a *App) cmdSaveCompFile(ctx context.Context, source, projectType, projectID, fileID string) error {
	if a.comp == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	src := comp.Source(source)
	if !src.Valid() {
		return fmt.Errorf("app: 未知资源源 %q", source)
	}
	if !comp.ProjectType(projectType).Valid() {
		return fmt.Errorf("app: 该资源类型暂不支持另存: %q", projectType)
	}
	file, err := a.comp.File(ctx, src, projectID, fileID)
	if err != nil {
		return err
	}
	defaultName := file.Name
	if defaultName == "" {
		defaultName = projectID + "-" + fileID
	}
	target, err := a.Platform.SaveFile(ctx, platform.FileDialogSpec{Title: "kusa", DefaultPath: defaultName})
	if errors.Is(err, platform.ErrDialogCanceled) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("app: 选择保存位置失败: %w", err)
	}
	if strings.TrimSpace(target) == "" {
		return nil
	}
	var task int64
	var taskCtx context.Context
	task, taskCtx = a.beginTask(ctx, "下载 "+file.Name, "comp", func(rctx context.Context) error {
		return a.comp.DownloadFile(rctx, file, target, func(p net.Progress) {
			a.tasks.Update(task, "", p.BytesDone, p.BytesTotal, float64(p.Speed))
		})
	})
	err = a.comp.DownloadFile(taskCtx, file, target, func(p net.Progress) {
		a.tasks.Update(task, "", p.BytesDone, p.BytesTotal, float64(p.Speed))
	})
	if err != nil {
		err = fmt.Errorf("app: 另存资源文件失败: %w", err)
	}
	a.tasks.Finish(task, err)
	return err
}

// cmdCompFavoriteGroups 返回收藏分组名。
func (a *App) cmdCompFavoriteGroups(ctx context.Context) ([]string, error) {
	if a.comp == nil {
		return nil, fmt.Errorf("app: 尚未启动")
	}
	return a.comp.FavoriteGroups(ctx)
}

// cmdCreateCompFavoriteGroup 创建收藏分组。
func (a *App) cmdCreateCompFavoriteGroup(ctx context.Context, name string) error {
	if a.comp == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	return a.comp.CreateFavoriteGroup(ctx, name)
}

// cmdRenameCompFavoriteGroup 重命名收藏分组。
func (a *App) cmdRenameCompFavoriteGroup(ctx context.Context, oldName, newName string) error {
	if a.comp == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	return a.comp.RenameFavoriteGroup(ctx, oldName, newName)
}

// cmdDeleteCompFavoriteGroup 删除收藏分组。
func (a *App) cmdDeleteCompFavoriteGroup(ctx context.Context, name string) error {
	if a.comp == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	return a.comp.DeleteFavoriteGroup(ctx, name)
}

// cmdSetCompFavoriteGroup 把收藏移动到指定分组。
func (a *App) cmdSetCompFavoriteGroup(ctx context.Context, source, projectID, group string) error {
	if a.comp == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	src := comp.Source(source)
	if !src.Valid() {
		return fmt.Errorf("app: 未知资源源 %q", source)
	}
	return a.comp.SetFavoriteGroup(ctx, src, projectID, group)
}

// cmdCheckModUpdates 检查实例已启用模组的可用更新。
func (a *App) cmdCheckModUpdates(ctx context.Context, instanceName string) ([]ui.ModUpdateView, error) {
	if a.comp == nil {
		return nil, fmt.Errorf("app: 尚未启动")
	}
	inst, layout, err := a.instanceLayout(ctx, instanceName)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(layout.ModsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("app: 读取模组目录失败: %w", err)
	}
	var locals []comp.LocalModFile
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || strings.HasSuffix(strings.ToLower(name), ".disabled") || !strings.HasSuffix(strings.ToLower(name), ".jar") {
			continue
		}
		sum, murmur, hashErr := comp.FingerprintFile(filepath.Join(layout.ModsDir, name))
		if hashErr != nil {
			continue
		}
		locals = append(locals, comp.LocalModFile{
			FileName: name,
			SHA1:     sum,
			Murmur2:  strconv.FormatUint(uint64(murmur), 10),
		})
	}
	if len(locals) == 0 {
		return nil, nil
	}
	updates, err := a.comp.CheckModUpdates(ctx, locals, a.instanceGameVersion(ctx, inst.VersionID), modrinthLoader(inst.VersionID))
	if err != nil {
		return nil, fmt.Errorf("app: 检查模组更新失败: %w", err)
	}
	views := make([]ui.ModUpdateView, 0, len(updates))
	for _, update := range updates {
		views = append(views, ui.ModUpdateView{
			FileName: update.FileName, Matched: update.Source != "",
			Source: string(update.Source), ProjectID: update.ProjectID, ProjectTitle: update.ProjectTitle,
			InstalledVersion: update.InstalledVersion, LatestVersion: update.LatestVersion,
			LatestFileID: update.LatestFileID, HasUpdate: update.HasUpdate,
		})
	}
	return views, nil
}

// instanceGameVersion 取实例所基于的 Minecraft 原版版本；读不到清单时退回版本 id。
func (a *App) instanceGameVersion(ctx context.Context, versionID string) string {
	_ = ctx
	return a.localGameVersion(versionID)
}

// localGameVersion 读取实例对应的原版 Minecraft 版本；沿 inheritsFrom 追溯到本地根清单。
func (a *App) localGameVersion(versionID string) string {
	current := versionID
	for i := 0; i < 16 && current != ""; i++ {
		path := filepath.Join(a.Root, "versions", current, current+".json")
		data, err := os.ReadFile(path)
		if err != nil {
			return current
		}
		var manifest version.Manifest
		if json.Unmarshal(data, &manifest) != nil {
			return current
		}
		if manifest.GameVersion != "" {
			return manifest.GameVersion
		}
		if manifest.InheritsFrom == "" || manifest.InheritsFrom == current {
			return current
		}
		current = manifest.InheritsFrom
	}
	return versionID
}

// modrinthLoader 从版本 id 推断 Modrinth 加载器名（更新检查只支持其枚举的加载器）。
func modrinthLoader(versionID string) string {
	lower := strings.ToLower(versionID)
	switch {
	case strings.Contains(lower, "neoforge"):
		return "neoforge"
	case strings.Contains(lower, "forge"):
		return "forge"
	case strings.Contains(lower, "quilt"):
		return "quilt"
	case strings.Contains(lower, "fabric"):
		return "fabric"
	}
	switch kind := loader.Detect(versionID); kind {
	case loader.Fabric, loader.Forge, loader.NeoForge, loader.Quilt:
		return string(kind)
	default:
		return ""
	}
}

// instanceVersionInfo 沿本地版本清单继承链一次推导实例的原版版本与加载器标识。
// 原版版本与 localGameVersion 的本地结果一致；加载器从继承链各清单的库顺序推断，
// 与合并后清单的库顺序相同。全程只读本地文件，不会为缺失的父版本发起网络请求。
func (a *App) instanceVersionInfo(name string) (gameVersion, loaderID string) {
	current := name
	var libs []version.Library
	for i := 0; i < 16 && current != ""; i++ {
		path := filepath.Join(a.Root, "versions", current, current+".json")
		data, err := os.ReadFile(path)
		if err != nil {
			return current, loaderFromLibraries(libs)
		}
		var manifest version.Manifest
		if json.Unmarshal(data, &manifest) != nil {
			return current, loaderFromLibraries(libs)
		}
		libs = append(libs, manifest.Libraries...)
		if manifest.GameVersion != "" {
			return manifest.GameVersion, loaderFromLibraries(libs)
		}
		if manifest.InheritsFrom == "" || manifest.InheritsFrom == current {
			return current, loaderFromLibraries(libs)
		}
		current = manifest.InheritsFrom
	}
	return name, loaderFromLibraries(libs)
}

// loaderFromLibraries 从合并后的库列表推断依赖解析使用的加载器标识。
func loaderFromLibraries(libraries []version.Library) string {
	for _, lib := range libraries {
		lower := strings.ToLower(lib.Name)
		switch {
		case strings.Contains(lower, "fabric-loader"):
			return "fabric"
		case strings.Contains(lower, "quilt-loader"):
			return "quilt"
		case strings.Contains(lower, "neoforge"):
			return "neoforge"
		case strings.Contains(lower, "minecraftforge") || strings.Contains(lower, ":forge"):
			return "forge"
		case strings.Contains(lower, "liteloader"):
			return "liteloader"
		case strings.Contains(lower, "optifine"):
			return "optifine"
		}
	}
	return ""
}

// cmdUpdateCompMod 下载指定新版本并替换实例中的模组文件。
func (a *App) cmdUpdateCompMod(ctx context.Context, instanceName, oldFileName, source, projectID, fileID string) error {
	if a.comp == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	src := comp.Source(source)
	if !src.Valid() {
		return fmt.Errorf("app: 未知资源源 %q", source)
	}
	_, layout, err := a.instanceLayout(ctx, instanceName)
	if err != nil {
		return err
	}
	file, err := a.comp.File(ctx, src, projectID, fileID)
	if err != nil {
		return err
	}
	if strings.ContainsAny(file.Name, "/\\") || file.Name == "" || file.Name == "." || file.Name == ".." {
		return fmt.Errorf("app: 模组文件名 %q 非法", file.Name)
	}
	if err := os.MkdirAll(layout.ModsDir, 0o755); err != nil {
		return fmt.Errorf("app: 创建模组目录失败: %w", err)
	}
	target := filepath.Join(layout.ModsDir, file.Name)
	taskName := "更新 " + oldFileName
	if oldFileName == "" {
		taskName = "更新 " + file.Name
	}
	var task int64
	var taskCtx context.Context
	task, taskCtx = a.beginTask(ctx, taskName, "comp", func(rctx context.Context) error {
		return a.updateCompModFile(rctx, task, layout.ModsDir, target, oldFileName, file)
	})
	err = a.updateCompModFile(taskCtx, task, layout.ModsDir, target, oldFileName, file)
	a.tasks.Finish(task, err)
	return err
}

// updateCompModFile 下载并替换模组文件，新文件校验成功后再删除旧文件名。
func (a *App) updateCompModFile(ctx context.Context, task int64, modsDir, target, oldFileName string, file comp.File) error {
	err := a.comp.DownloadFile(ctx, file, target, func(p net.Progress) {
		a.tasks.Update(task, "", p.BytesDone, p.BytesTotal, float64(p.Speed))
	})
	if err != nil {
		return fmt.Errorf("app: 更新模组失败: %w", err)
	}
	if oldFileName != "" && oldFileName != file.Name {
		_ = os.Remove(filepath.Join(modsDir, oldFileName))
	}
	return nil
}

func (a *App) cmdSearchComp(ctx context.Context, q ui.CompQuery) ([]ui.CompProjectView, int, error) {
	if a.comp == nil {
		return nil, 0, fmt.Errorf("app: 尚未启动")
	}
	src := comp.Source(q.Source)
	if !src.Valid() {
		return nil, 0, fmt.Errorf("app: 未知资源源 %q", q.Source)
	}
	projectType := comp.ProjectType(q.ProjectType)
	if !projectType.Valid() {
		return nil, 0, fmt.Errorf("app: 该资源类型暂不支持检索: %q", q.ProjectType)
	}
	result, err := a.comp.Search(ctx, comp.Query{
		Source: src, Search: q.Search, ProjectType: projectType,
		GameVersion: q.GameVersion, Loader: q.Loader, Categories: q.Categories, Sort: q.Sort,
		Page: q.Page, PageSize: q.PageSize,
	})
	if err != nil {
		return nil, 0, err
	}
	favorite := map[string]bool{}
	if favs, ferr := a.comp.Favorites(ctx); ferr == nil {
		for _, f := range favs {
			favorite[string(f.Source)+"/"+f.ProjectID] = true
		}
	}
	views := make([]ui.CompProjectView, 0, len(result.Projects))
	for _, p := range result.Projects {
		views = append(views, compProjectView(p, favorite[string(p.Source)+"/"+p.ID]))
	}
	return views, result.Total, nil
}

// compProjectView 把项目模型转成 UI 只读视图。
func compProjectView(p comp.Project, favorite bool) ui.CompProjectView {
	return ui.CompProjectView{
		Source: string(p.Source), ID: p.ID, ProjectType: string(p.Type), Slug: p.Slug, Title: p.Title,
		Summary: p.Summary, IconURL: p.IconURL, Categories: p.Categories,
		Downloads: p.Downloads, UpdatedAt: p.UpdatedAt.Unix(), Favorite: favorite,
	}
}

// cmdCompFiles 返回项目文件列表。
func (a *App) cmdCompFiles(ctx context.Context, source, projectID string) ([]ui.CompFileView, error) {
	if a.comp == nil {
		return nil, fmt.Errorf("app: 尚未启动")
	}
	src := comp.Source(source)
	if !src.Valid() {
		return nil, fmt.Errorf("app: 未知资源源 %q", source)
	}
	files, err := a.comp.Files(ctx, src, projectID, comp.FileFilter{})
	if err != nil {
		return nil, err
	}
	views := make([]ui.CompFileView, 0, len(files))
	for _, f := range files {
		views = append(views, ui.CompFileView{
			Source: string(f.Source), ID: f.ID, Name: f.Name, Version: f.Version,
			ReleaseType:  releaseTypeLabel(f.ReleaseType),
			GameVersions: f.GameVersions, Loaders: f.Loaders, Size: f.Size,
			PublishedAt: f.PublishedAt.Unix(),
		})
	}
	return views, nil
}

// cmdCompFavorites 返回收藏项目详情。
func (a *App) cmdCompFavorites(ctx context.Context) ([]ui.CompProjectView, error) {
	if a.comp == nil {
		return nil, fmt.Errorf("app: 尚未启动")
	}
	favs, err := a.comp.Favorites(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]ui.CompProjectView, 0, len(favs))
	var firstErr error
	for _, f := range favs {
		p, perr := a.comp.Project(ctx, f.Source, f.ProjectID)
		if perr != nil {
			if firstErr == nil {
				firstErr = perr
			}
			continue
		}
		view := compProjectView(p, true)
		view.Group = f.Group
		views = append(views, view)
	}
	if len(views) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return views, nil
}

// cmdToggleCompFavorite 添加或取消收藏。
func (a *App) cmdToggleCompFavorite(ctx context.Context, source, projectID, title, summary string, on bool) error {
	if a.comp == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	return a.comp.ToggleFavorite(ctx, comp.Source(source), projectID, on)
}

// findCompFileBySource 在指定资源站按文件 ID 查找目标文件。
func findCompFileBySource(ctx context.Context, client *comp.Client, src comp.Source, projectID, fileID string) (comp.File, error) {
	files, err := client.Files(ctx, src, projectID, comp.FileFilter{})
	if err != nil {
		return comp.File{}, fmt.Errorf("app: 获取资源项目 %s 文件失败: %w", projectID, err)
	}
	for _, f := range files {
		if fileID == "" || f.ID == fileID {
			return f, nil
		}
	}
	return comp.File{}, fmt.Errorf("app: 资源项目 %s 未找到文件 %s", projectID, fileID)
}

// cmdInstallComp 下载资源项目文件（含必需依赖）到实例目录；整合包下载后自动导入。
// dataPackDir 校验目标存档位于当前实例 saves 下且含 level.dat，返回其 datapacks 目录。
func dataPackDir(savesDir, worldID string) (string, error) {
	worldID = strings.TrimSpace(worldID)
	if worldID == "" {
		return "", fmt.Errorf("app: 安装数据包必须指定目标存档")
	}
	if worldID == "." || worldID == ".." || filepath.Base(worldID) != worldID || strings.ContainsAny(worldID, `/\`) {
		return "", fmt.Errorf("app: 目标存档标识非法: %q", worldID)
	}
	worldDir := filepath.Join(savesDir, worldID)
	if info, err := os.Stat(worldDir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("app: 目标存档 %q 不存在", worldID)
	}
	if _, err := os.Stat(filepath.Join(worldDir, "level.dat")); err != nil {
		return "", fmt.Errorf("app: 目标存档 %q 缺少 level.dat: %w", worldID, err)
	}
	return filepath.Join(worldDir, "datapacks"), nil
}

// cmdInstallComp 下载资源项目文件（含必需依赖）到实例目录；整合包下载后自动导入。
func (a *App) cmdInstallComp(ctx context.Context, req ui.CompInstallRequest) error {
	if a.comp == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	src := comp.Source(req.Source)
	if !src.Valid() {
		return fmt.Errorf("app: 未知资源源 %q", req.Source)
	}
	pt := comp.ProjectType(req.ProjectType)
	if !pt.Valid() {
		return fmt.Errorf("app: 该资源类型暂不支持安装: %q", req.ProjectType)
	}
	if req.FileID == "" {
		return fmt.Errorf("app: 缺少资源文件 ID")
	}

	var layout instance.Layout
	destDir := ""
	if pt != comp.Modpack {
		if strings.TrimSpace(req.Instance) == "" {
			return fmt.Errorf("app: 下载资源需要指定实例")
		}
		inst, err := a.instances.Get(ctx, req.Instance)
		if err != nil {
			return err
		}
		dir, err := a.instances.Dir(inst.Name)
		if err != nil {
			return err
		}
		layout = instance.LayoutFor(a.Root, dir, inst.Isolated)
		if pt == comp.DataPack {
			destDir, err = dataPackDir(layout.SavesDir, req.TargetWorld)
			if err != nil {
				return err
			}
		}
	}

	file, err := findCompFileBySource(ctx, a.comp, src, req.ProjectID, req.FileID)
	if err != nil {
		return err
	}
	task, taskCtx := a.beginTask(ctx, "下载 "+file.Name, "comp", func(rctx context.Context) error {
		return a.cmdInstallComp(rctx, req)
	})

	if pt == comp.Modpack {
		dest := filepath.Join(a.CacheDir, "downloads", file.Name)
		err = a.downloader.Download(taskCtx, net.Task{
			URL: file.URL, SHA1: file.SHA1, Size: file.Size, Dest: dest,
			OnProgress: func(p net.Progress) {
				a.tasks.Update(task, "", p.BytesDone, p.BytesTotal, float64(p.Speed))
			},
		})
		if err != nil {
			a.tasks.Finish(task, err)
			return fmt.Errorf("app: 下载整合包失败: %w", err)
		}
		a.tasks.Update(task, "导入整合包", file.Size, file.Size, 0)
		err = a.cmdImportModpack(taskCtx, dest)
		a.tasks.Finish(task, err)
		return err
	}

	if pt == comp.World {
		dest := filepath.Join(a.CacheDir, "downloads", file.Name)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			a.tasks.Finish(task, err)
			return fmt.Errorf("app: 创建世界下载目录失败: %w", err)
		}
		err = a.downloader.Download(taskCtx, net.Task{
			URL: file.URL, SHA1: file.SHA1, Size: file.Size, Dest: dest,
			OnProgress: func(p net.Progress) {
				a.tasks.Update(task, "", p.BytesDone, p.BytesTotal, float64(p.Speed))
			},
		})
		if err != nil {
			a.tasks.Finish(task, err)
			return fmt.Errorf("app: 下载世界失败: %w", err)
		}
		a.tasks.Update(task, "导入世界", file.Size, file.Size, 0)
		err = a.cmdImportSave(taskCtx, req.Instance, dest)
		a.tasks.Finish(task, err)
		return err
	}
	if destDir == "" {
		destDir = layout.ModsDir
	}
	switch pt {
	case comp.ResourcePack:
		destDir = filepath.Join(layout.GameDir, "resourcepacks")
	case comp.Shader:
		destDir = filepath.Join(layout.GameDir, "shaderpacks")
	}
	var plan comp.InstallPlan
	if a.configSnapshot().Manage.AutoInstallDeps {
		plan, err = a.comp.ResolveDependencies(taskCtx, file, comp.DepOptions{
			GameVersion: req.GameVersion, Loader: req.Loader,
		})
		if err != nil {
			a.tasks.Finish(task, err)
			return err
		}
	} else {
		plan = comp.InstallPlan{Files: []comp.File{file}}
	}
	var mu sync.Mutex
	_, err = a.comp.Download(taskCtx, plan, destDir, func(p net.Progress) {
		mu.Lock()
		defer mu.Unlock()
		a.tasks.Update(task, "", p.BytesDone, p.BytesTotal, float64(p.Speed))
		if a.Bus != nil {
			a.Bus.Publish(event.TopicDownloadProgress, event.DownloadProgress{
				Name: file.Name, Source: string(src), Done: p.BytesDone, Total: p.BytesTotal, SpeedBPS: float64(p.Speed),
			})
		}
	})
	a.tasks.Finish(task, err)
	if err != nil {
		return fmt.Errorf("app: 下载资源文件失败: %w", err)
	}
	return nil
}

// cmdListAccounts 返回账号列表与活跃账号 ID。
