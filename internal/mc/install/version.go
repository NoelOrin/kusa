package install

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/log"
	"github.com/NoelOrin/kusa/internal/mc/java"
	"github.com/NoelOrin/kusa/internal/mc/loader"
	"github.com/NoelOrin/kusa/internal/mc/version"
	"github.com/NoelOrin/kusa/internal/net"
)

// VersionInstaller 把版本目录、加载器注册表、安装管线与下载器编排为一次版本安装。
// 它同时实现 modpack.GameInstaller，供整合包导入复用。
type VersionInstaller struct {
	Root     string
	CacheDir string
	// JavaDir 是托管 Java 安装根目录；与配置中的手动 Java 路径一起参与自动选择。
	JavaDir    string
	Catalog    *version.Catalog
	Loaders    *loader.Registry
	Downloader *net.Downloader
	Bus        *event.Bus
	GetConfig  func() config.Launcher
	// Log 是可选的结构化日志器。
	Log *slog.Logger
}

// VersionSpec 是一次安装选择的加载器组合。
//
// Main 是主加载器（Forge/NeoForge/Fabric/LegacyFabric/LabyMod）；
// OptiFine 与 LiteLoader 是可叠加的附加加载器，主加载器可以为空。
type VersionSpec struct {
	VersionID         string
	Main              loader.Kind
	MainVersion       string
	UseOptiFine       bool
	OptiFineVersion   string
	UseLiteLoader     bool
	LiteLoaderVersion string
	// TargetID 指定实例目录名；非空时版本直接安装到 versions/<TargetID> 并以 TargetID 作为清单 id。
	TargetID string
}

// resolvedLoader 是一个已解析的加载器 Profile 与其原始子清单。
type resolvedLoader struct {
	profile loader.Profile
	kind    loader.Kind
	child   version.Manifest
}

// loaderSpec 返回需要解析的加载器列表。
func (s VersionSpec) loaderSpecs() []loader.Spec {
	var out []loader.Spec
	if s.Main != "" && s.Main != loader.Vanilla {
		out = append(out, loader.Spec{Kind: s.Main, GameVersion: s.VersionID, LoaderVersion: s.MainVersion})
	}
	if s.UseOptiFine {
		out = append(out, loader.Spec{Kind: loader.OptiFine, GameVersion: s.VersionID, LoaderVersion: s.OptiFineVersion})
	}
	if s.UseLiteLoader {
		out = append(out, loader.Spec{Kind: loader.LiteLoader, GameVersion: s.VersionID, LoaderVersion: s.LiteLoaderVersion})
	}
	return out
}

// InstallVersion 安装原版版本与可选加载器，并发布 progress。
//
// 单一加载器入口供整合包导入复用；界面安装使用 InstallSelected 获取最终版本 id。
func (in *VersionInstaller) InstallVersion(ctx context.Context, versionID, loaderID, loaderVersion string, onProgress func(Progress)) error {
	spec := VersionSpec{VersionID: versionID}
	kind := loader.Kind(strings.TrimSpace(loaderID))
	switch kind {
	case "", loader.Vanilla:
	case loader.OptiFine:
		spec.UseOptiFine, spec.OptiFineVersion = true, loaderVersion
	case loader.LiteLoader:
		spec.UseLiteLoader, spec.LiteLoaderVersion = true, loaderVersion
	default:
		spec.Main, spec.MainVersion = kind, loaderVersion
	}
	_, err := in.InstallSelected(ctx, spec, onProgress)
	return err
}

// InstallSelected 按加载器组合安装版本，返回落盘后的最终版本 id。
//
// 失败或取消时回滚本次安装创建或覆盖的版本核心文件；共享库与资源保留复用。
func (in *VersionInstaller) InstallSelected(ctx context.Context, spec VersionSpec, onProgress func(Progress)) (finalID string, err error) {
	versionID := strings.TrimSpace(spec.VersionID)
	if versionID == "" {
		return "", fmt.Errorf("install: 安装版本缺少版本 id")
	}
	spec.VersionID = versionID
	logger := log.OrDiscard(in.Log)
	defer func() {
		if err != nil {
			logger.Warn("版本安装失败", log.KeyInstance, finalID, "version", versionID, log.KeyErr, err)
		} else {
			logger.Info("版本安装完成", log.KeyInstance, finalID, "version", versionID)
		}
	}()
	cfg := in.GetConfig()
	vanilla, err := in.Catalog.Resolve(ctx, versionID)
	if err != nil {
		return "", fmt.Errorf("install: 解析版本 %s 失败: %w", versionID, err)
	}

	loaderSpecs := spec.loaderSpecs()
	resolved := make([]resolvedLoader, 0, len(loaderSpecs))
	intermediateDirs := make([]string, 0, len(loaderSpecs))
	for _, ls := range loaderSpecs {
		if err := ls.Validate(); err != nil {
			return "", fmt.Errorf("install: %w", err)
		}
		profile, resolveErr := in.Loaders.Resolve(ctx, ls, loader.ResolveOptions{
			GameDir:  in.Root,
			JavaPath: cfg.JavaPath,
			CacheDir: filepath.Join(in.CacheDir, "loaders"),
		})
		if resolveErr != nil {
			return "", fmt.Errorf("install: 解析加载器 %s 失败: %w", ls.Kind, resolveErr)
		}
		if strings.TrimSpace(profile.VersionID) == "" {
			return "", fmt.Errorf("install: 加载器 %s 未返回版本 id", ls.Kind)
		}
		resolved = append(resolved, resolvedLoader{profile: profile, kind: ls.Kind})
	}

	finalID = versionID
	if len(resolved) == 1 {
		finalID = resolved[0].profile.VersionID
	} else if len(resolved) > 1 {
		finalID = combinedVersionID(versionID, resolved)
	}

	targetID := finalID
	if t := strings.TrimSpace(spec.TargetID); t != "" {
		targetID = t
	}
	versionDir := filepath.Join(in.Root, "versions", targetID)
	recovery, err := Begin(versionDir, finalID)
	if err != nil {
		return "", err
	}
	var vanillaDir string
	rollback := func(cause error) (string, error) {
		if recovery != nil {
			if rollbackErr := recovery.Rollback(); rollbackErr != nil {
				cause = errors.Join(cause, fmt.Errorf("install: 回滚安装失败: %w", rollbackErr))
			}
			recovery = nil
		}
		if vanillaDir != "" {
			_ = os.RemoveAll(vanillaDir)
			vanillaDir = ""
		}
		for _, dir := range intermediateDirs {
			_ = os.RemoveAll(dir)
		}
		return "", cause
	}

	if len(resolved) > 0 {
		// 安装器步骤（如 Forge）需要原版清单已在 versions 下落盘。
		vanillaDirPath := filepath.Join(in.Root, "versions", versionID)
		if _, statErr := os.Stat(vanillaDirPath); os.IsNotExist(statErr) {
			vanillaDir = vanillaDirPath
		}
		if writeErr := WriteVersionManifest(in.Root, versionID, vanilla); writeErr != nil {
			return rollback(writeErr)
		}
		for _, rl := range resolved {
			for _, art := range rl.profile.Artifacts {
				task := net.Task{URL: art.URL, Mirrors: art.Mirrors, Dest: art.Dest, SHA1: art.SHA1, Size: art.Size}
				if dlErr := in.Downloader.Download(ctx, task); dlErr != nil {
					return rollback(fmt.Errorf("install: 下载加载器安装器失败: %w", dlErr))
				}
			}
		}
		// 记录安装器步骤会创建的中间版本目录，非最终版本目录在读取清单后清理。
		createdStepDirs := map[string]bool{}
		for i := range resolved {
			rl := &resolved[i]
			if len(rl.profile.Steps) > 0 {
				javaPath, javaErr := in.chosenJava(ctx, cfg, vanilla)
				if javaErr != nil {
					return rollback(javaErr)
				}
				for stepIdx := range rl.profile.Steps {
					step := &rl.profile.Steps[stepIdx]
					stepDir := filepath.Dir(step.ExpectManifest)
					if stepDir != versionDir && !createdStepDirs[stepDir] {
						if _, statErr := os.Stat(stepDir); os.IsNotExist(statErr) {
							createdStepDirs[stepDir] = true
							intermediateDirs = append(intermediateDirs, stepDir)
						}
					}
					data, runErr := loader.RunInstaller(ctx, rl.profile.Steps[stepIdx], javaPath)
					if runErr != nil {
						return rollback(fmt.Errorf("install: 运行加载器安装器失败: %w", runErr))
					}
					var child version.Manifest
					if jsonErr := json.Unmarshal(data, &child); jsonErr != nil {
						return rollback(fmt.Errorf("install: 解析加载器清单 %s 失败: %w", rl.kind, jsonErr))
					}
					rl.child = child
				}
			} else {
				if len(rl.profile.ManifestJSON) == 0 {
					return rollback(fmt.Errorf("install: 加载器 %s 未返回版本清单", rl.kind))
				}
				var child version.Manifest
				if jsonErr := json.Unmarshal(rl.profile.ManifestJSON, &child); jsonErr != nil {
					return rollback(fmt.Errorf("install: 解析加载器清单 %s 失败: %w", rl.kind, jsonErr))
				}
				rl.child = child
			}
		}
		// 中间占位清单已读入内存，非最终版本目录清理掉，避免残留。
		for _, dir := range intermediateDirs {
			_ = os.RemoveAll(dir)
		}
		intermediateDirs = nil
	}

	merged := vanilla
	for _, rl := range orderLoaderManifests(resolved) {
		if rl.kind == loader.LiteLoader || rl.kind == loader.OptiFine {
			// 子清单只包含叠加内容；inheritsFrom 由最终合并清单移除。
			rl.child.ID = ""
		}
		merged = version.Merge(merged, rl.child)
	}
	if len(resolved) > 0 {
		merged.InheritsFrom = ""
	}
	merged.ID = targetID
	// 合并清单不再保留继承链，显式记录原始 Minecraft 版本供启动时选择参数。
	merged.GameVersion = versionID

	manifestPath := filepath.Join(versionDir, targetID+".json")
	if _, statErr := os.Stat(manifestPath); os.IsNotExist(statErr) {
		recovery.RegisterCreated(manifestPath)
	}
	if writeErr := WriteVersionManifest(in.Root, targetID, merged); writeErr != nil {
		return rollback(writeErr)
	}

	env := CurrentEnvironment()
	buildOpts := BuildOptions{PreferMojang: cfg.PreferMojang, Mirrors: cfg.DownloadMirrors}
	if merged.AssetIndex != nil && merged.AssetIndex.ID != "" {
		index, indexErr := in.Catalog.AssetIndex(ctx, merged)
		if indexErr != nil {
			return rollback(fmt.Errorf("install: 获取资源索引失败: %w", indexErr))
		}
		buildOpts.AssetIndex = index
	}
	layout := Layout{Root: in.Root, VersionID: targetID}
	plan, planErr := BuildWithOptions(merged, layout, env, buildOpts)
	if planErr != nil {
		return rollback(fmt.Errorf("install: 规划版本 %s 安装失败: %w", finalID, planErr))
	}
	jarPath := filepath.Join(versionDir, targetID+".jar")
	if _, statErr := os.Stat(jarPath); os.IsNotExist(statErr) {
		recovery.RegisterCreated(jarPath)
	}
	nativesDir := filepath.Join(versionDir, "natives")
	if _, statErr := os.Stat(nativesDir); os.IsNotExist(statErr) {
		recovery.RegisterCreated(nativesDir)
	}

	var mu sync.Mutex
	report := func(p Progress) {
		mu.Lock()
		defer mu.Unlock()
		if in.Bus != nil {
			in.Bus.Publish(event.TopicInstallProgress, event.InstallProgress{
				VersionID: finalID,
				Step:      string(StageDownload),
				Done:      p.Done,
				Total:     p.Total,
			})
		}
		if onProgress != nil {
			onProgress(p)
		}
	}
	if execErr := Execute(ctx, plan, in.Downloader, report); execErr != nil {
		return rollback(fmt.Errorf("install: 安装版本 %s 失败: %w", finalID, execErr))
	}
	if commitErr := recovery.Commit(); commitErr != nil {
		// 安装已成功，仅备份清理失败：不回滚已安装内容。
		recovery = nil
		return targetID, fmt.Errorf("install: 清理安装备份失败: %w", commitErr)
	}
	recovery = nil
	return targetID, nil
}

// orderLoaderManifests 按固定合并顺序返回参与合并的加载器。
func orderLoaderManifests(resolved []resolvedLoader) []resolvedLoader {
	order := []loader.Kind{
		loader.OptiFine, loader.Forge, loader.NeoForge, loader.Kind("cleanroom"),
		loader.LiteLoader, loader.Fabric, loader.LegacyFabric, loader.LabyMod,
	}
	out := make([]resolvedLoader, 0, len(resolved))
	for _, kind := range order {
		for _, rl := range resolved {
			if rl.kind == kind {
				out = append(out, rl)
				break
			}
		}
	}
	return out
}

// combinedVersionID 为多加载器组合生成稳定版本 id：原版版本号加各加载器后缀，
// 后缀按加载器的固定顺序拼接。
func combinedVersionID(gameVersion string, resolved []resolvedLoader) string {
	byKind := make(map[loader.Kind]loader.Profile, len(resolved))
	for _, rl := range resolved {
		byKind[rl.kind] = rl.profile
	}
	var b strings.Builder
	b.WriteString(gameVersion)
	appendPart := func(kind loader.Kind, format string) {
		p, ok := byKind[kind]
		if !ok {
			return
		}
		fmt.Fprintf(&b, format, safeVersionPart(p.LoaderVersion))
	}
	appendPart(loader.Fabric, "-Fabric_%s")
	appendPart(loader.LegacyFabric, "-LegacyFabric_%s")
	appendPart(loader.LabyMod, "-LabyMod_%s")
	appendPart(loader.Forge, "-Forge_%s")
	appendPart(loader.NeoForge, "-NeoForge_%s")
	if _, ok := byKind[loader.LiteLoader]; ok {
		b.WriteString("-LiteLoader")
	}
	if p, ok := byKind[loader.OptiFine]; ok {
		display := strings.TrimPrefix(p.LoaderVersion, gameVersion+"-OptiFine_")
		display = strings.TrimPrefix(display, "OptiFine_")
		b.WriteString("-OptiFine_" + safeVersionPart(display))
	}
	return b.String()
}

// safeVersionPart 把版本号中的空白替换为下划线，保证可作目录名。
func safeVersionPart(raw string) string {
	raw = strings.TrimSpace(strings.SplitN(raw, "+", 2)[0])
	raw = strings.ReplaceAll(raw, " ", "_")
	raw = strings.ReplaceAll(raw, "/", "_")
	raw = strings.ReplaceAll(raw, "\\", "_")
	return raw
}

// chosenJava 为安装器步骤选择满足清单要求的 Java。
func (in *VersionInstaller) chosenJava(ctx context.Context, cfg config.Launcher, manifest version.Manifest) (string, error) {
	req, ok := java.RequirementFromManifest(manifest)
	if !ok {
		req = java.Requirement{Major: 8}
	}
	rt, err := java.Pick(ctx, cfg, req, java.Options{ManagedDir: in.JavaDir})
	if err != nil {
		return "", fmt.Errorf("install: 加载器安装需要可用的 Java: %w", err)
	}
	return rt.Path, nil
}

// WriteVersionManifest 原子写入 versions/<id>/<id>.json。
func WriteVersionManifest(root, id string, m version.Manifest) error {
	dir := filepath.Join(root, "versions", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("install: 创建版本目录失败: %w", err)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("install: 序列化版本清单失败: %w", err)
	}
	path := filepath.Join(dir, id+".json")
	tmp, err := os.CreateTemp(dir, ".manifest-*.tmp")
	if err != nil {
		return fmt.Errorf("install: 创建清单临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return fmt.Errorf("install: 写入版本清单失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("install: 关闭版本清单失败: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("install: 替换版本清单失败: %w", err)
	}
	return nil
}
