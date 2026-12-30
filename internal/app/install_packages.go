package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/NoelOrin/kusa/internal/mc/loader"
	"github.com/NoelOrin/kusa/internal/mc/version"
	"github.com/NoelOrin/kusa/internal/net"
	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/ui"
)

// cmdListPackageVersions 返回安装包页面的版本或安装器列表。
func (a *App) cmdListPackageVersions(ctx context.Context, loaderID, gameVersion string) ([]ui.PackageVersionView, error) {
	if a.loaders == nil {
		return nil, fmt.Errorf("app: 尚未启动")
	}
	loaderID = strings.TrimSpace(loaderID)
	gameVersion = strings.TrimSpace(gameVersion)
	if loaderID == "" {
		return nil, fmt.Errorf("app: 缺少加载器标识")
	}
	kind := loader.Kind(loaderID)
	if gameVersion == "" {
		files, err := a.loaders.Installers(ctx, kind)
		if err != nil {
			return nil, err
		}
		views := make([]ui.PackageVersionView, 0, len(files))
		for _, file := range files {
			views = append(views, ui.PackageVersionView{Version: file.Version, ReleaseType: file.ReleaseType})
		}
		return views, nil
	}
	entries, err := a.loaders.Versions(ctx, kind, gameVersion)
	if err != nil {
		return nil, err
	}
	views := make([]ui.PackageVersionView, 0, len(entries))
	for _, entry := range entries {
		if entry.InstallerJarURL == "" {
			continue
		}
		views = append(views, ui.PackageVersionView{Version: entry.Version, ReleaseType: entry.ReleaseType})
	}
	return views, nil
}

// cmdSaveMinecraftVersion 另存版本清单与客户端核心 jar，与 PCL CE SaveVersionAsync 一致。
func (a *App) cmdSaveMinecraftVersion(ctx context.Context, versionID string) error {
	if a.catalog == nil || a.downloader == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	versionID = strings.TrimSpace(versionID)
	if err := validatePackageVersionID(versionID); err != nil {
		return err
	}
	task, taskCtx := a.beginTask(ctx, "另存版本 "+versionID, "package", func(rctx context.Context) error {
		return a.cmdSaveMinecraftVersion(rctx, versionID)
	})
	err := a.saveMinecraftVersion(taskCtx, task, versionID, false)
	a.tasks.Finish(task, err)
	return err
}

// cmdSaveMinecraftServer 另存版本清单与服务端核心 jar。
func (a *App) cmdSaveMinecraftServer(ctx context.Context, versionID string) error {
	if a.catalog == nil || a.downloader == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	versionID = strings.TrimSpace(versionID)
	if err := validatePackageVersionID(versionID); err != nil {
		return err
	}
	task, taskCtx := a.beginTask(ctx, "下载服务端 "+versionID, "package", func(rctx context.Context) error {
		return a.cmdSaveMinecraftServer(rctx, versionID)
	})
	err := a.saveMinecraftVersion(taskCtx, task, versionID, true)
	a.tasks.Finish(task, err)
	return err
}

// validatePackageVersionID 拒绝含路径分隔符的版本 id，避免另存路径越界。
func validatePackageVersionID(versionID string) error {
	if versionID == "" || filepath.Base(versionID) != versionID || strings.ContainsAny(versionID, "/\\") {
		return fmt.Errorf("app: 版本 id %q 非法", versionID)
	}
	return nil
}

// saveMinecraftVersion 执行版本或服务端另存；server 为 true 时下载服务端核心。
func (a *App) saveMinecraftVersion(ctx context.Context, task int64, versionID string, server bool) error {
	dir, err := a.Platform.OpenDir(ctx, platform.FileDialogSpec{Title: "kusa"})
	if errors.Is(err, platform.ErrDialogCanceled) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("app: 选择保存目录失败: %w", err)
	}
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	manifest, err := a.catalog.Resolve(ctx, versionID)
	if err != nil {
		return fmt.Errorf("app: 读取版本 %s 清单失败: %w", versionID, err)
	}
	versionDir := filepath.Join(dir, versionID)
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		return fmt.Errorf("app: 创建保存目录失败: %w", err)
	}
	if err := writePackageManifest(filepath.Join(versionDir, versionID+".json"), manifest); err != nil {
		return err
	}
	a.tasks.Update(task, "写入版本清单", 1, 2, 0)
	var artifact *version.Artifact
	fileName := versionID + ".jar"
	step := "下载客户端"
	if server {
		artifact = manifest.Downloads.Server
		fileName = versionID + "-server.jar"
		step = "下载服务端"
	} else {
		artifact = manifest.Downloads.Client
	}
	if artifact == nil || artifact.URL == "" {
		return fmt.Errorf("app: 版本 %s 没有可用的%s下载", versionID, step)
	}
	a.tasks.Update(task, step, 0, artifact.Size, 0)
	err = a.downloader.Download(ctx, net.Task{
		URL: artifact.URL, SHA1: artifact.SHA1, Size: artifact.Size,
		Dest: filepath.Join(versionDir, fileName),
		OnProgress: func(p net.Progress) {
			a.tasks.Update(task, "", p.BytesDone, p.BytesTotal, float64(p.Speed))
		},
	})
	if err != nil {
		return fmt.Errorf("app: %s失败: %w", step, err)
	}
	a.tasks.Update(task, "完成", artifact.Size, artifact.Size, 0)
	return nil
}

// writePackageManifest 原子写入另存的版本清单。
func writePackageManifest(path string, manifest version.Manifest) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("app: 序列化版本清单失败: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("app: 写入版本清单失败: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("app: 保存版本清单失败: %w", err)
	}
	return nil
}

// cmdSaveLoaderPackage 弹窗选择保存位置并下载加载器安装器，对齐 PCL CE 的「保存安装器」。
func (a *App) cmdSaveLoaderPackage(ctx context.Context, loaderID, gameVersion, versionValue string) error {
	if a.loaders == nil || a.downloader == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	loaderID = strings.TrimSpace(loaderID)
	gameVersion = strings.TrimSpace(gameVersion)
	versionValue = strings.TrimSpace(versionValue)
	if loaderID == "" || versionValue == "" {
		return fmt.Errorf("app: 保存安装器缺少加载器或版本")
	}
	kind := loader.Kind(loaderID)
	file, err := a.findLoaderPackage(ctx, kind, gameVersion, versionValue)
	if err != nil {
		return err
	}
	target, err := a.Platform.SaveFile(ctx, platform.FileDialogSpec{
		Title: "kusa", Filter: "JAR 安装器 (*.jar)|*.jar", DefaultPath: file.FileName,
	})
	if errors.Is(err, platform.ErrDialogCanceled) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("app: 选择安装器保存位置失败: %w", err)
	}
	if strings.TrimSpace(target) == "" {
		return nil
	}
	var task int64
	var taskCtx context.Context
	task, taskCtx = a.beginTask(ctx, "保存 "+file.FileName, "package", func(rctx context.Context) error {
		return a.downloadPackageFile(rctx, task, target, file.URL, file.FileName)
	})
	err = a.downloadPackageFile(taskCtx, task, target, file.URL, file.FileName)
	a.tasks.Finish(task, err)
	return err
}

// findLoaderPackage 按标识重新解析要下载的安装器条目，避免信任界面传入的地址。
func (a *App) findLoaderPackage(ctx context.Context, kind loader.Kind, gameVersion, versionValue string) (loader.PackageFile, error) {
	if gameVersion == "" {
		files, err := a.loaders.Installers(ctx, kind)
		if err != nil {
			return loader.PackageFile{}, err
		}
		for _, file := range files {
			if file.Version == versionValue {
				return file, nil
			}
		}
		return loader.PackageFile{}, fmt.Errorf("app: 加载器 %s 没有安装器版本 %s", kind, versionValue)
	}
	entries, err := a.loaders.Versions(ctx, kind, gameVersion)
	if err != nil {
		return loader.PackageFile{}, err
	}
	for _, entry := range entries {
		if entry.Version != versionValue {
			continue
		}
		if entry.InstallerJarURL == "" {
			return loader.PackageFile{}, fmt.Errorf("app: 加载器 %s 版本 %s 没有安装器下载地址", kind, versionValue)
		}
		fileName := entry.FileName
		if fileName == "" {
			if parsed, parseErr := url.Parse(entry.InstallerJarURL); parseErr == nil {
				fileName = path.Base(parsed.Path)
			}
		}
		if fileName == "" || fileName == "." || fileName == "/" {
			fileName = string(kind) + "-" + strings.ReplaceAll(versionValue, " ", "_") + "-installer.jar"
		}
		return loader.PackageFile{Kind: kind, GameVersion: gameVersion, Version: entry.Version, URL: entry.InstallerJarURL, FileName: fileName}, nil
	}
	return loader.PackageFile{}, fmt.Errorf("app: 加载器 %s 在 Minecraft %s 下没有版本 %s", kind, gameVersion, versionValue)
}

// downloadPackageFile 下载安装包文件并在 task>=0 时更新任务进度。
func (a *App) downloadPackageFile(ctx context.Context, task int64, dest, rawURL, name string) error {
	err := a.downloader.Download(ctx, net.Task{
		URL: rawURL, Dest: dest,
		OnProgress: func(p net.Progress) {
			if task >= 0 {
				a.tasks.Update(task, name, p.BytesDone, p.BytesTotal, float64(p.Speed))
			}
		},
	})
	if err != nil {
		return fmt.Errorf("app: 下载 %s 失败: %w", name, err)
	}
	return nil
}
