package java

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/NoelOrin/kusa/internal/platform"
)

// Source 是一个 Java 候选路径来源。
type Source interface {
	// Name 返回来源名称，用于错误信息。
	Name() string
	// Discover 返回候选 java 可执行文件的绝对路径。
	Discover(ctx context.Context) ([]string, error)
}

// ProbeFailure 记录一个候选路径探测失败的原因。
type ProbeFailure struct {
	// Path 是探测失败的候选路径。
	Path string
	// Err 是探测错误。
	Err error
}

// Scanner 并发探测多个来源发现的 Java 候选。
type Scanner struct {
	// Sources 是候选来源列表。
	Sources []Source
	// Concurrency 是并发探测上限；0 表示默认值 4。
	Concurrency int
}

// ScanResult 是扫描结果：可用运行时与逐路径探测失败。
type ScanResult struct {
	// Runtimes 是探测成功的运行时，按 Path 排序。
	Runtimes []Runtime
	// Failures 是探测失败的候选，按 Path 排序。
	Failures []ProbeFailure
}

// PathSource 从 PATH 环境变量查找 java。
type PathSource struct{}

// Name 返回来源名称。
func (PathSource) Name() string { return "path" }

// Discover 用 exec.LookPath 查找 java；未安装时返回空列表。
func (PathSource) Discover(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := exec.LookPath("java")
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("java: 在 PATH 查找 java 失败: %w", err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("java: 解析 java 路径失败: %w", err)
	}
	return []string{abs}, nil
}

// DirSource 扫描已知 JDK 安装目录布局；Roots 为空时使用当前平台默认根目录。
type DirSource struct {
	// Roots 是待扫描的根目录列表。
	Roots []string
}

// Name 返回来源名称。
func (DirSource) Name() string { return "dir" }

// Discover 在根目录下查找 bin/java（macOS 也识别 Contents/Home/bin/java）。
func (s DirSource) Discover(ctx context.Context) ([]string, error) {
	roots := s.Roots
	if len(roots) == 0 {
		roots = defaultJavaRoots()
	}
	exe := "java"
	if runtime.GOOS == "windows" {
		exe = "java.exe"
	}
	seen := make(map[string]bool)
	var out []string
	for _, root := range roots {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if root == "" {
			continue
		}
		found, err := findJavaUnder(ctx, root, exe)
		if err != nil {
			return nil, err
		}
		for _, p := range found {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

func findJavaUnder(ctx context.Context, root, exe string) ([]string, error) {
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("java: 检查目录 %s 失败: %w", root, err)
	}
	if !info.IsDir() {
		return nil, nil
	}
	var out []string
	var walk func(dir string, depth int) error
	walk = func(dir string, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if depth > 5 {
			return nil
		}
		for _, rel := range [][]string{{"bin", exe}, {"Contents", "Home", "bin", exe}} {
			candidate := filepath.Join(append([]string{dir}, rel...)...)
			if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() {
				out = append(out, candidate)
				return nil
			}
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil //nolint:nilerr // 目录不可读时跳过该目录
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			switch e.Name() {
			case "bin", "Contents", "lib", "conf", "include", "legal", "man", "jmods":
				continue
			}
			if err := walk(filepath.Join(dir, e.Name()), depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root, 0); err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}

func defaultJavaRoots() []string {
	switch runtime.GOOS {
	case "windows":
		var roots []string
		if pf := os.Getenv("ProgramFiles"); pf != "" {
			roots = append(roots,
				filepath.Join(pf, "Java"),
				filepath.Join(pf, "Eclipse Adoptium"),
				filepath.Join(pf, "Microsoft"),
				filepath.Join(pf, "AdoptOpenJDK"),
			)
		}
		if pf86 := os.Getenv("ProgramFiles(x86)"); pf86 != "" {
			roots = append(roots, filepath.Join(pf86, "Java"))
		}
		return roots
	case "darwin":
		return []string{"/Library/Java/JavaVirtualMachines"}
	default:
		return []string{"/usr/lib/jvm"}
	}
}

// RegistrySource 经平台能力读取系统登记的 Java 安装路径。
type RegistrySource struct {
	// Reader 是平台注册表读取能力。
	Reader platform.RegistryJavaReader
}

// Name 返回来源名称。
func (RegistrySource) Name() string { return "registry" }

// Discover 读取注册表登记的 java 可执行路径。
func (s RegistrySource) Discover(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.Reader == nil {
		return nil, fmt.Errorf("java: 注册表来源缺少读取能力: %w", platform.ErrUnsupported)
	}
	paths, err := s.Reader.ReadJavaInstalls(ctx)
	if err != nil {
		return nil, fmt.Errorf("java: 读取注册表 Java 安装失败: %w", err)
	}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, fmt.Errorf("java: 解析注册表路径 %q 失败: %w", p, err)
		}
		out = append(out, abs)
	}
	sort.Strings(out)
	return out, nil
}

// NewDefaultSources 返回默认的候选取源：PATH、已知目录、注册表。
func NewDefaultSources(os platform.OS) []Source {
	if os == nil {
		os = platform.Current()
	}
	return []Source{PathSource{}, DirSource{}, RegistrySource{Reader: os}}
}

// Options 描述系统默认来源之外的 Java 发现范围。
type Options struct {
	// ManagedDir 是启动器托管 Java 安装的根目录；空表示不扫描托管目录。
	ManagedDir string
	// ExtraPaths 是用户手动添加的 Java 可执行文件或目录。
	ExtraPaths []string
}

// Sources 返回按优先级排列的候选取源：托管目录、手动路径、系统默认来源。
//
// 托管目录排在前面，避免同一份运行时被系统来源抢先认领后无法在管理页删除；
// 手动路径同理排在系统默认来源之前。
func (o Options) Sources(plat platform.OS) []Source {
	if plat == nil {
		plat = platform.Current()
	}
	sources := make([]Source, 0, 5)
	if strings.TrimSpace(o.ManagedDir) != "" {
		sources = append(sources, DirSource{Roots: []string{o.ManagedDir}})
	}
	var dirs, files []string
	for _, p := range o.ExtraPaths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			dirs = append(dirs, p)
		} else {
			files = append(files, p)
		}
	}
	if len(dirs) > 0 {
		sources = append(sources, DirSource{Roots: dirs})
	}
	if len(files) > 0 {
		sources = append(sources, staticPathsSource{paths: files})
	}
	return append(sources, NewDefaultSources(plat)...)
}

// Scan 发现、去重、并发探测候选 Java。
func (s Scanner) Scan(ctx context.Context) (ScanResult, error) {
	if err := ctx.Err(); err != nil {
		return ScanResult{}, fmt.Errorf("java: 扫描已取消: %w", err)
	}
	var candidates []string
	seen := make(map[string]bool)
	for _, src := range s.Sources {
		paths, err := src.Discover(ctx)
		if err != nil {
			if errors.Is(err, platform.ErrUnsupported) {
				continue
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return ScanResult{}, fmt.Errorf("java: 扫描已取消: %w", err)
			}
			return ScanResult{}, fmt.Errorf("java: 来源 %s 扫描失败: %w", src.Name(), err)
		}
		for _, p := range paths {
			if ctx.Err() != nil {
				return ScanResult{}, fmt.Errorf("java: 扫描已取消: %w", ctx.Err())
			}
			abs, err := filepath.Abs(p)
			if err != nil {
				return ScanResult{}, fmt.Errorf("java: 解析候选路径 %q 失败: %w", p, err)
			}
			key := abs
			if resolved, err := filepath.EvalSymlinks(abs); err == nil {
				key = resolved
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			candidates = append(candidates, abs)
		}
	}
	sort.Strings(candidates)

	conc := s.Concurrency
	if conc <= 0 {
		conc = 4
	}
	sem := make(chan struct{}, conc)
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		result   ScanResult
		firstCtx error
	)
	for _, path := range candidates {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		go func(path string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			rt, err := Probe(ctx, path)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if ctx.Err() != nil {
					if firstCtx == nil {
						firstCtx = ctx.Err()
					}
					return
				}
				result.Failures = append(result.Failures, ProbeFailure{Path: path, Err: err})
				return
			}
			result.Runtimes = append(result.Runtimes, rt)
		}(path)
	}
	wg.Wait()
	if firstCtx != nil || ctx.Err() != nil {
		err := ctx.Err()
		if err == nil {
			err = firstCtx
		}
		return ScanResult{}, fmt.Errorf("java: 扫描已取消: %w", err)
	}
	sort.Slice(result.Runtimes, func(a, b int) bool { return result.Runtimes[a].Path < result.Runtimes[b].Path })
	sort.Slice(result.Failures, func(a, b int) bool { return result.Failures[a].Path < result.Failures[b].Path })
	return result, nil
}

// staticPathsSource 把调用方额外提供的可执行文件路径作为候选来源。
type staticPathsSource struct {
	paths []string
}

func (staticPathsSource) Name() string { return "extra" }

func (s staticPathsSource) Discover(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var out []string
	for _, p := range s.paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			out = append(out, p)
		}
	}
	return out, nil
}
