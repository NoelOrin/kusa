package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/mc/java"
	"github.com/NoelOrin/kusa/internal/net"
	"github.com/NoelOrin/kusa/internal/ui"
)

// cmdListJava 探测托管目录、手动路径与系统来源的 Java 运行时。
func (a *App) cmdListJava(ctx context.Context) ([]ui.JavaView, error) {
	cfg := a.configSnapshot()
	sources := java.Options{ManagedDir: a.JavaDir, ExtraPaths: cfg.JavaPaths}.Sources(a.Platform)
	res, err := (java.Scanner{Sources: sources}).Scan(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]ui.JavaView, 0, len(res.Runtimes))
	for _, rt := range res.Runtimes {
		views = append(views, a.javaViewFor(rt, cfg))
	}
	sort.SliceStable(views, func(i, j int) bool {
		if di, dj := javaSourceOrder(views[i].Source), javaSourceOrder(views[j].Source); di != dj {
			return di < dj
		}
		if views[i].Major != views[j].Major {
			return views[i].Major > views[j].Major
		}
		return views[i].Path < views[j].Path
	})
	return views, nil
}

// javaSourceOrder 让托管 Java 排在手动与系统来源之前，便于管理页优先展示可删除项。
func javaSourceOrder(source string) int {
	switch source {
	case ui.JavaSourceManaged:
		return 0
	case ui.JavaSourceManual:
		return 1
	default:
		return 2
	}
}

// javaViewFor 把探测到的运行时转成 UI 视图，并按托管目录与手动路径判定来源。
func (a *App) javaViewFor(rt java.Runtime, cfg config.Launcher) ui.JavaView {
	source := ui.JavaSourceSystem
	switch {
	case java.IsManaged(a.JavaDir, rt.Path):
		source = ui.JavaSourceManaged
	case containsJavaPath(cfg.JavaPaths, rt.Path):
		source = ui.JavaSourceManual
	}
	return ui.JavaView{
		Path: rt.Path, Version: rt.Version, Vendor: rt.Vendor,
		Major: rt.MajorVersion, Bits: rt.Bits, Source: source,
	}
}

// cmdInstallJava 从 Adoptium 下载并安装指定主版本的 Java 到托管目录。
func (a *App) cmdInstallJava(ctx context.Context, major int) (ui.JavaView, error) {
	plan, err := java.ResolveDownload(ctx, java.DownloadSpec{Major: major, DataDir: a.DataDir})
	if err != nil {
		return ui.JavaView{}, err
	}
	archive := filepath.Join(a.CacheDir, "java", archiveFileName(plan.ArchiveURL))
	task, taskCtx := a.beginTask(ctx, fmt.Sprintf("下载 Java %d", major), "java", func(rctx context.Context) error {
		_, retryErr := a.cmdInstallJava(rctx, major)
		return retryErr
	})
	err = a.downloader.Download(taskCtx, net.Task{
		URL: plan.ArchiveURL, Size: plan.Size, Dest: archive,
		OnProgress: func(p net.Progress) {
			a.tasks.Update(task, "", p.BytesDone, p.BytesTotal, float64(p.Speed))
		},
	})
	if err == nil && plan.SHA256 != "" {
		err = verifySHA256File(archive, plan.SHA256)
	}
	if err != nil {
		a.tasks.Finish(task, err)
		return ui.JavaView{}, fmt.Errorf("app: 下载 Java %d 失败: %w", major, err)
	}
	a.tasks.Update(task, "解压 Java", plan.Size, plan.Size, 0)
	rt, err := java.InstallArchive(taskCtx, archive, plan.DestDir, plan.HomeSubdir, func(p java.DownloadProgress) {
		a.tasks.Update(task, "解压 Java", p.Done, p.Total, 0)
	})
	a.tasks.Finish(task, err)
	if err != nil {
		return ui.JavaView{}, err
	}
	_ = os.Remove(archive)
	return a.javaViewFor(rt, a.configSnapshot()), nil
}

// cmdAddJava 校验手动选择的 Java 可执行文件并写入配置的手动列表。
func (a *App) cmdAddJava(ctx context.Context, raw string) (ui.JavaView, error) {
	path := strings.TrimSpace(raw)
	if path == "" {
		return ui.JavaView{}, fmt.Errorf("app: 未选择 Java 可执行文件")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return ui.JavaView{}, fmt.Errorf("app: 解析 Java 路径 %q 失败: %w", path, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return ui.JavaView{}, fmt.Errorf("app: 读取 Java 路径 %q 失败: %w", abs, err)
	}
	if info.IsDir() {
		return ui.JavaView{}, fmt.Errorf("app: %q 是目录，请选择 bin/java 或 bin/java.exe", abs)
	}
	rt, err := java.Probe(ctx, abs)
	if err != nil {
		return ui.JavaView{}, fmt.Errorf("app: 添加 Java 失败: %w", err)
	}
	cfg := a.configSnapshot()
	if !java.IsManaged(a.JavaDir, abs) && !containsJavaPath(cfg.JavaPaths, abs) {
		cfg.JavaPaths = append(append([]string(nil), cfg.JavaPaths...), abs)
		if err := a.SetConfig(ctx, cfg); err != nil {
			return ui.JavaView{}, fmt.Errorf("app: 保存 Java 列表失败: %w", err)
		}
		cfg = a.configSnapshot()
	}
	return a.javaViewFor(rt, cfg), nil
}

// cmdRemoveJava 删除托管的 Java 安装目录，或把路径移出手动添加列表。
//
// 删除托管 Java 时同时清理指向它的全局默认与手动条目；系统 Java 不允许经此移除。
func (a *App) cmdRemoveJava(ctx context.Context, raw string) error {
	path := strings.TrimSpace(raw)
	if path == "" {
		return fmt.Errorf("app: 缺少要移除的 Java 路径")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("app: 解析 Java 路径 %q 失败: %w", path, err)
	}
	cfg := a.configSnapshot()
	managed := java.IsManaged(a.JavaDir, abs)
	manual := containsJavaPath(cfg.JavaPaths, abs)
	if !managed && !manual {
		return fmt.Errorf("app: 只能删除已下载或手动添加的 Java: %s", abs)
	}
	if managed {
		if err := java.RemoveManaged(a.JavaDir, abs); err != nil {
			return fmt.Errorf("app: 删除 Java 失败: %w", err)
		}
	}
	changed := false
	if manual {
		kept := make([]string, 0, len(cfg.JavaPaths))
		for _, p := range cfg.JavaPaths {
			if !sameJavaPath(p, abs) {
				kept = append(kept, p)
			}
		}
		cfg.JavaPaths = kept
		changed = true
	}
	if cfg.JavaPath != "" {
		if sameJavaPath(cfg.JavaPath, abs) {
			cfg.JavaPath = ""
			changed = true
		} else if managed && java.IsManaged(a.JavaDir, cfg.JavaPath) {
			if _, statErr := os.Stat(cfg.JavaPath); statErr != nil {
				cfg.JavaPath = ""
				changed = true
			}
		}
	}
	if !changed {
		return nil
	}
	if err := a.SetConfig(ctx, cfg); err != nil {
		return fmt.Errorf("app: 保存 Java 配置失败: %w", err)
	}
	return nil
}

// containsJavaPath 判断路径列表里是否已有同一路径。
func containsJavaPath(paths []string, path string) bool {
	for _, p := range paths {
		if sameJavaPath(p, path) {
			return true
		}
	}
	return false
}

// sameJavaPath 按绝对路径归一化比较两个 Java 路径。
func sameJavaPath(a, b string) bool {
	if strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" {
		return false
	}
	ca, errA := filepath.Abs(a)
	cb, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return filepath.Clean(ca) == filepath.Clean(cb)
}

// archiveFileName 从下载地址取归档文件名并去掉查询串。
func archiveFileName(raw string) string {
	name := filepath.Base(strings.SplitN(raw, "?", 2)[0])
	if name == "" || name == "." || name == "/" {
		name = "java-archive.tar.gz"
	}
	return name
}

// verifySHA256File 校验文件 SHA-256。
func verifySHA256File(path, want string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, want) {
		return fmt.Errorf("app: 文件校验和不匹配: got %s want %s", got, want)
	}
	return nil
}
