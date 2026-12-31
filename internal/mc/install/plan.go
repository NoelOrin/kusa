// Package install 规划并执行 Minecraft 版本的安装。
//
// 安装被拆成「规划」与「执行」两步：Plan 只根据清单算出要下载什么、
// 放到哪里，不碰网络；Execute 才真正下载。这样下载计划可以单测，
// 也能在 UI 上先展示总量再让用户确认。VersionInstaller 在此之上编排原版、加载器组合、
// Java 选择与回滚，是完整版本安装的领域入口。
package install

import (
	"fmt"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/NoelOrin/kusa/internal/mc/version"

	dl "github.com/NoelOrin/kusa/internal/net"
	"github.com/NoelOrin/kusa/internal/net/sources"
)

// assetsBaseURL 是 Mojang 资源对象的官方根地址。
const assetsBaseURL = "https://resources.download.minecraft.net"

// Layout 是安装目标的目录结构。
type Layout struct {
	// Root 是游戏根目录（.minecraft 等价物）。
	Root string
	// VersionID 是版本 id。
	VersionID string
}

func (l Layout) versionDir() string { return filepath.Join(l.Root, "versions", l.VersionID) }

// ManifestPath 是版本清单落盘路径。
func (l Layout) ManifestPath() string { return filepath.Join(l.versionDir(), l.VersionID+".json") }

// JarPath 是客户端 jar 路径。
func (l Layout) JarPath() string { return filepath.Join(l.versionDir(), l.VersionID+".jar") }

// LibraryPath 把 Maven 坐标转成库目录下的路径；唯一实现在 version 包。
func LibraryPath(layout Layout, maven string) (string, error) {
	return version.LibraryPath(layout.Root, maven)
}

// MavenToPath 把 Maven 坐标转成仓库相对路径；唯一实现在 version 包。
func MavenToPath(maven string) (string, error) {
	return version.MavenToPath(maven)
}

// BuildOptions 是规划下载源、资源索引与 native 覆盖表的可选参数。
type BuildOptions struct {
	// PreferMojang 为 true 时优先使用官方源，否则优先镜像源。
	PreferMojang bool
	// Mirrors 是用户配置的额外镜像根地址，优先于内置镜像。
	Mirrors []string
	// Overrides 是 LWJGL native 替换表。
	Overrides version.NativeOverrides
	// AssetIndex 是已解析的资源索引；非空时把全部资源对象纳入下载计划。
	AssetIndex version.AssetIndexData
}

// Plan 是一次安装要下载的全部内容。
type Plan struct {
	Layout Layout
	// Tasks 按可并行顺序排列。
	Tasks []dl.Task
	// Natives 是解压出的 native 库，按 jar 路径索引。
	Natives []Native
	// VirtualAssets 是 legacy/virtual 索引需要建立映射的资源对象，无下载地址。
	VirtualAssets []version.Asset
}

// Native 描述一个需要解压的 native 库。
type Native struct {
	// JarPath 是 native jar 的绝对路径。
	JarPath string
	// Exclude 是解压时排除的条目。
	Exclude []string
}

// Build 根据合并后的清单规划安装内容。
func Build(manifest version.Manifest, layout Layout, env version.Environment) (Plan, error) {
	return BuildWithOptions(manifest, layout, env, BuildOptions{})
}

// BuildWithOptions 结合资源索引、镜像与 native 覆盖表规划全部下载任务。
func BuildWithOptions(manifest version.Manifest, layout Layout, env version.Environment, opts BuildOptions) (Plan, error) {
	if manifest.ID == "" {
		return Plan{}, fmt.Errorf("install: 清单缺少 id")
	}

	b := planBuilder{plan: Plan{Layout: layout}, opts: opts}

	// 客户端 jar。
	if c := manifest.Downloads.Client; c != nil {
		b.addTask(sources.KindClientJar, c.URL, layout.JarPath(), c.SHA1, c.Size)
	}

	// 资源索引。
	if manifest.AssetIndex != nil && manifest.AssetIndex.ID != "" {
		b.addTask(sources.KindManifest, manifest.AssetIndex.URL,
			filepath.Join(layout.Root, "assets", "indexes", manifest.AssetIndex.ID+".json"),
			manifest.AssetIndex.SHA1, 0)
	}

	// 资源索引指向的全部 assets 对象；虚拟映射仅登记，不重复下载。
	for _, a := range version.ResolveAssets(opts.AssetIndex, assetsBaseURL, layout.Root) {
		if a.URL == "" {
			b.plan.VirtualAssets = append(b.plan.VirtualAssets, a)
			continue
		}
		b.addTask(sources.KindAssets, a.URL, a.Path, a.Hash, a.Size)
	}

	// 库与 native：统一由 version 解析规则、路径、覆盖表与系统别名。
	libs, err := version.ResolveLibraries(manifest, env, layout.Root, opts.Overrides)
	if err != nil {
		return Plan{}, fmt.Errorf("install: 解析库失败: %w", err)
	}
	for _, lib := range libs {
		if lib.IsLocal {
			continue
		}
		if lib.URL != "" {
			b.addTask(sources.KindLibrary, lib.URL, lib.Path, lib.SHA1, lib.Size)
		}
		if lib.Native {
			b.plan.Natives = append(b.plan.Natives, Native{
				JarPath: lib.Path,
				Exclude: lib.Exclude,
			})
		}
	}

	return b.plan, nil
}

// planBuilder 生成带 sources.For 候选地址的下载任务。
type planBuilder struct {
	plan Plan
	opts BuildOptions
}

func (b *planBuilder) addTask(kind sources.Kind, rawURL, dest, sha1 string, size int64) {
	if rawURL == "" {
		return
	}
	var candidates []string
	if u, err := url.Parse(rawURL); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		for _, mirror := range b.opts.Mirrors {
			candidates = append(candidates, strings.TrimRight(mirror, "/")+u.EscapedPath())
		}
	}
	candidates = append(candidates, sources.For(kind, rawURL, b.opts.PreferMojang)...)

	seen := make(map[string]bool, len(candidates))
	urls := make([]string, 0, len(candidates))
	for _, u := range candidates {
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		urls = append(urls, u)
	}
	b.plan.Tasks = append(b.plan.Tasks, dl.Task{
		URL:     rawURL,
		Sources: urls,
		Dest:    dest,
		SHA1:    sha1,
		Size:    size,
	})
}

// CurrentEnvironment 按当前进程推断规则求值环境。
func CurrentEnvironment() version.Environment {
	return version.Environment{OS: runtime.GOOS, Arch: mapArch(runtime.GOARCH)}
}

func mapArch(arch string) string {
	switch arch {
	case "amd64":
		return "x64"
	case "arm64":
		return "arm64"
	case "386":
		return "x86"
	default:
		return arch
	}
}
