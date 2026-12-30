package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/mc/install"
	"github.com/NoelOrin/kusa/internal/mc/java"
	"github.com/NoelOrin/kusa/internal/mc/loader"
	"github.com/NoelOrin/kusa/internal/mc/version"
	"github.com/NoelOrin/kusa/internal/net"
)

// versionInstaller 把版本目录、加载器注册表、安装管线与下载器编排为一次版本安装。
// 它同时实现 modpack.GameInstaller，供整合包导入复用。
type versionInstaller struct {
	root       string
	cacheDir   string
	catalog    *version.Catalog
	loaders    *loader.Registry
	downloader *net.Downloader
	bus        *event.Bus
	getConfig  func() config.Launcher
}

// InstallVersion 安装原版版本与可选加载器，并发布 install.progress。
//
// versionID 是 Minecraft 纯版本号；loaderID 为空或 vanilla 表示原版。
func (in *versionInstaller) InstallVersion(ctx context.Context, versionID, loaderID, loaderVersion string, onProgress func(install.Progress)) error {
	if strings.TrimSpace(versionID) == "" {
		return fmt.Errorf("app: 安装版本缺少版本 id")
	}
	cfg := in.getConfig()
	vanilla, err := in.catalog.Resolve(ctx, versionID)
	if err != nil {
		return fmt.Errorf("app: 解析版本 %s 失败: %w", versionID, err)
	}

	finalID := versionID
	merged := vanilla
	kind := loader.Kind(strings.TrimSpace(loaderID))
	if kind != "" && kind != loader.Vanilla {
		spec := loader.Spec{Kind: kind, GameVersion: versionID, LoaderVersion: loaderVersion}
		if err := spec.Validate(); err != nil {
			return fmt.Errorf("app: %w", err)
		}
		profile, err := in.loaders.Resolve(ctx, spec, loader.ResolveOptions{
			GameDir:  in.root,
			JavaPath: cfg.JavaPath,
			CacheDir: filepath.Join(in.cacheDir, "loaders"),
		})
		if err != nil {
			return fmt.Errorf("app: 解析加载器 %s 失败: %w", kind, err)
		}
		finalID = profile.VersionID
		// 安装器步骤（如 Forge）需要原版清单已在 game/versions 下落盘。
		if err := writeVersionManifest(in.root, versionID, vanilla); err != nil {
			return err
		}
		for _, art := range profile.Artifacts {
			task := net.Task{URL: art.URL, Mirrors: art.Mirrors, Dest: art.Dest, SHA1: art.SHA1, Size: art.Size}
			if err := in.downloader.Download(ctx, task); err != nil {
				return fmt.Errorf("app: 下载加载器安装器失败: %w", err)
			}
		}
		if len(profile.Steps) > 0 {
			javaPath, err := in.chosenJava(ctx, cfg, vanilla)
			if err != nil {
				return err
			}
			for _, step := range profile.Steps {
				if _, err := loader.RunInstaller(ctx, step, javaPath); err != nil {
					return fmt.Errorf("app: 运行加载器安装器失败: %w", err)
				}
			}
			nested, err := in.catalog.Resolve(ctx, finalID)
			if err != nil {
				return fmt.Errorf("app: 读取加载器生成的清单失败: %w", err)
			}
			merged = nested
		} else {
			if len(profile.ManifestJSON) == 0 {
				return fmt.Errorf("app: 加载器 %s 未返回版本清单", kind)
			}
			var child version.Manifest
			if err := json.Unmarshal(profile.ManifestJSON, &child); err != nil {
				return fmt.Errorf("app: 解析加载器清单失败: %w", err)
			}
			merged = version.Merge(vanilla, child)
		}
		merged.ID = finalID
		merged.InheritsFrom = ""
	}
	// 合并清单不再保留继承链，显式记录原始 Minecraft 版本供启动时选择参数。
	merged.GameVersion = versionID

	if err := writeVersionManifest(in.root, finalID, merged); err != nil {
		return err
	}

	env := install.CurrentEnvironment()
	buildOpts := install.BuildOptions{PreferMojang: cfg.PreferMojang, Mirrors: cfg.DownloadMirrors}
	if merged.AssetIndex != nil && merged.AssetIndex.ID != "" {
		index, err := in.catalog.AssetIndex(ctx, merged)
		if err != nil {
			return fmt.Errorf("app: 获取资源索引失败: %w", err)
		}
		buildOpts.AssetIndex = index
	}
	plan, err := install.BuildWithOptions(merged, install.Layout{Root: in.root, VersionID: finalID}, env, buildOpts)
	if err != nil {
		return fmt.Errorf("app: 规划版本 %s 安装失败: %w", finalID, err)
	}

	var mu sync.Mutex
	report := func(p install.Progress) {
		mu.Lock()
		defer mu.Unlock()
		if in.bus != nil {
			in.bus.Publish(event.TopicInstallProgress, event.InstallProgress{
				VersionID: finalID,
				Step:      string(install.StageDownload),
				Done:      p.Done,
				Total:     p.Total,
			})
		}
		if onProgress != nil {
			onProgress(p)
		}
	}
	if err := install.Execute(ctx, plan, in.downloader, report); err != nil {
		return fmt.Errorf("app: 安装版本 %s 失败: %w", finalID, err)
	}
	return nil
}

// chosenJava 为安装器步骤选择满足清单要求的 Java。
func (in *versionInstaller) chosenJava(ctx context.Context, cfg config.Launcher, manifest version.Manifest) (string, error) {
	req, ok := java.RequirementFromManifest(manifest)
	if !ok {
		req = java.Requirement{Major: 8}
	}
	rt, err := java.Pick(ctx, cfg, req)
	if err != nil {
		return "", fmt.Errorf("app: 加载器安装需要可用的 Java: %w", err)
	}
	return rt.Path, nil
}

// writeVersionManifest 原子写入 versions/<id>/<id>.json。
func writeVersionManifest(root, id string, m version.Manifest) error {
	dir := filepath.Join(root, "versions", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("app: 创建版本目录失败: %w", err)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("app: 序列化版本清单失败: %w", err)
	}
	path := filepath.Join(dir, id+".json")
	tmp, err := os.CreateTemp(dir, ".manifest-*.tmp")
	if err != nil {
		return fmt.Errorf("app: 创建清单临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return fmt.Errorf("app: 写入版本清单失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("app: 关闭版本清单失败: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("app: 替换版本清单失败: %w", err)
	}
	return nil
}
