package app

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/NoelOrin/kusa/internal/mc/comp"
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
		data, readErr := os.ReadFile(filepath.Join(layout.ModsDir, name))
		if readErr != nil {
			continue
		}
		sum := sha1.Sum(data)
		locals = append(locals, comp.LocalModFile{
			FileName: name,
			SHA1:     hex.EncodeToString(sum[:]),
			Murmur2:  strconv.FormatUint(uint64(comp.Murmur2Fingerprint(data)), 10),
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

// localGameVersion 从已安装的本地清单读取原版版本号；缺失或损坏时回退版本 id。
func (a *App) localGameVersion(versionID string) string {
	path := filepath.Join(a.Root, "versions", versionID, versionID+".json")
	data, err := os.ReadFile(path)
	if err == nil {
		var manifest version.Manifest
		if json.Unmarshal(data, &manifest) == nil && strings.TrimSpace(manifest.GameVersion) != "" {
			return manifest.GameVersion
		}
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
