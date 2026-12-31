package java

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/NoelOrin/kusa/internal/platform"
)

// adoptiumAPIBase 是 Adoptium（Temurin）发行版 API 根地址，测试可替换。
var adoptiumAPIBase = "https://api.adoptium.net/v3"

var (
	httpClientMu       sync.RWMutex
	httpClientOverride *http.Client
)

// SetHTTPClient 设置 Java 下载使用的 HTTP 客户端；nil 恢复默认客户端。
func SetHTTPClient(c *http.Client) {
	httpClientMu.Lock()
	defer httpClientMu.Unlock()
	httpClientOverride = c
}

func downloadHTTPClient() *http.Client {
	httpClientMu.RLock()
	defer httpClientMu.RUnlock()
	if httpClientOverride != nil {
		return httpClientOverride
	}
	return http.DefaultClient
}

// DownloadSpec 描述要下载的 Java 发行版。
type DownloadSpec struct {
	// Major 是 Java 主版本。
	Major int
	// OS 是目标系统（Go 或 Adoptium 命名）；空按当前系统。
	OS string
	// Arch 是目标架构（Go 或 Adoptium 命名）；空按当前架构。
	Arch string
	// Vendor 是发行商（Adoptium vendor 参数）；空为 eclipse（Temurin）。
	Vendor string
	// DataDir 是启动器数据目录；空时使用 platform.Current().DataDir()。
	DataDir string
}

// DownloadPlan 是一次 Java 下载与安装计划。
type DownloadPlan struct {
	// Version 是发行版版本串。
	Version string
	// ArchiveURL 是归档下载地址。
	ArchiveURL string
	// SHA256 是归档的 SHA-256 十六进制摘要。
	SHA256 string
	// HomeSubdir 是归档顶层目录下的 Java home 相对路径（macOS 为 Contents/Home）。
	HomeSubdir string
	// DestDir 是安装目标目录（<DataDir>/java/<vendor>-<major>-<os>-<arch>-<version>）。
	DestDir string
	// Size 是归档字节数。
	Size int64
}

// DownloadProgress 是下载/解压进度的只读快照。
type DownloadProgress struct {
	// Done 是已处理字节数。
	Done int64
	// Total 是总字节数。
	Total int64
	// Stage 是当前阶段（如 extract）。
	Stage string
}

type adoptiumAsset struct {
	Binary struct {
		Package struct {
			Checksum string `json:"checksum"`
			Link     string `json:"link"`
			Name     string `json:"name"`
			Size     int64  `json:"size"`
		} `json:"package"`
		Version struct {
			Major          int    `json:"major"`
			OpenJDKVersion string `json:"openjdk_version"`
		} `json:"version"`
	} `json:"binary"`
	Version struct {
		Semver         string `json:"semver"`
		OpenJDKVersion string `json:"openjdk_version"`
	} `json:"version"`
	ReleaseName string `json:"release_name"`
}

func adoptiumOS(v string) string {
	if v == "" {
		v = runtime.GOOS
	}
	switch strings.ToLower(v) {
	case "darwin", "macos", "mac", "osx":
		return "mac"
	case "windows", "win":
		return "windows"
	case "linux":
		return "linux"
	default:
		return strings.ToLower(v)
	}
}

func adoptiumArch(v string) string {
	if v == "" {
		v = runtime.GOARCH
	}
	switch strings.ToLower(v) {
	case "amd64", "x86_64", "x64":
		return "x64"
	case "arm64", "aarch64":
		return "aarch64"
	case "386", "x86", "i386":
		return "x86"
	case "arm":
		return "arm"
	default:
		return strings.ToLower(v)
	}
}

func adoptiumVendor(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	switch v {
	case "", "temurin", "adoptium", "eclipse":
		return "eclipse"
	default:
		return v
	}
}

// ResolveDownload 查询 Adoptium 发行版 API 生成下载计划。
func ResolveDownload(ctx context.Context, spec DownloadSpec) (DownloadPlan, error) {
	if spec.Major <= 0 {
		return DownloadPlan{}, fmt.Errorf("java: %w: Java 主版本 %d 非法", ErrDownloadFailed, spec.Major)
	}
	osName := adoptiumOS(spec.OS)
	arch := adoptiumArch(spec.Arch)
	vendor := adoptiumVendor(spec.Vendor)

	u := fmt.Sprintf("%s/assets/latest/%d/hotspot?os=%s&architecture=%s&image_type=jdk&vendor=%s",
		strings.TrimRight(adoptiumAPIBase, "/"), spec.Major,
		url.QueryEscape(osName), url.QueryEscape(arch), url.QueryEscape(vendor))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return DownloadPlan{}, fmt.Errorf("java: %w: 构造发行版请求失败: %w", ErrDownloadFailed, err)
	}
	resp, err := downloadHTTPClient().Do(req)
	if err != nil {
		return DownloadPlan{}, fmt.Errorf("java: %w: 查询发行版失败: %w", ErrDownloadFailed, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return DownloadPlan{}, fmt.Errorf("java: %w: 发行版 API 返回 %s", ErrDownloadFailed, resp.Status)
	}
	var assets []adoptiumAsset
	if err := json.NewDecoder(resp.Body).Decode(&assets); err != nil {
		return DownloadPlan{}, fmt.Errorf("java: %w: 解析发行版响应失败: %w", ErrDownloadFailed, err)
	}
	if len(assets) == 0 {
		return DownloadPlan{}, fmt.Errorf("java: %w: 没有匹配 Java %d 的发行版", ErrDownloadFailed, spec.Major)
	}
	a := assets[0]
	pkg := a.Binary.Package
	if pkg.Link == "" {
		return DownloadPlan{}, fmt.Errorf("java: %w: 发行版缺少归档地址", ErrDownloadFailed)
	}
	version := a.Version.Semver
	if version == "" {
		version = a.Binary.Version.OpenJDKVersion
	}
	if version == "" {
		version = a.ReleaseName
	}
	if version == "" {
		return DownloadPlan{}, fmt.Errorf("java: %w: 发行版缺少版本号", ErrDownloadFailed)
	}
	dataDir := strings.TrimSpace(spec.DataDir)
	if dataDir == "" {
		dataDir, err = platform.Current().DataDir()
		if err != nil {
			return DownloadPlan{}, fmt.Errorf("java: %w: 获取数据目录失败: %w", ErrDownloadFailed, err)
		}
	}
	leaf := fmt.Sprintf("%s-%d-%s-%s-%s", vendor, spec.Major, osName, arch, sanitizePathPart(version))
	plan := DownloadPlan{
		Version:    version,
		ArchiveURL: pkg.Link,
		SHA256:     strings.ToLower(strings.TrimSpace(pkg.Checksum)),
		HomeSubdir: "",
		DestDir:    filepath.Join(ManagedDir(dataDir), leaf),
		Size:       pkg.Size,
	}
	if osName == "mac" {
		plan.HomeSubdir = "Contents/Home"
	}
	return plan, nil
}

func sanitizePathPart(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|', ' ', '\t', '\n', '\r':
			return '_'
		default:
			return r
		}
	}, s)
}

// InstallArchive 解压 .zip/.tar.gz 到 dest，定位 Java home 并探测运行时。
//
// 路径穿越、符号链接与非归档文件名均被拒绝；onProgress 由本函数串行回调。
func InstallArchive(ctx context.Context, archivePath, dest, homeSubdir string, onProgress func(DownloadProgress)) (Runtime, error) {
	if err := ctx.Err(); err != nil {
		return Runtime{}, fmt.Errorf("java: 安装已取消: %w", err)
	}
	lower := strings.ToLower(archivePath)
	if !strings.HasSuffix(lower, ".zip") && !strings.HasSuffix(lower, ".tar.gz") && !strings.HasSuffix(lower, ".tgz") {
		return Runtime{}, fmt.Errorf("java: %w: 不支持的归档格式 %s", ErrDownloadFailed, archivePath)
	}
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return Runtime{}, fmt.Errorf("java: %w: 创建安装父目录失败: %w", ErrDownloadFailed, err)
	}
	staging, err := os.MkdirTemp(parent, ".java-install-*")
	if err != nil {
		return Runtime{}, fmt.Errorf("java: %w: 创建解压临时目录失败: %w", ErrDownloadFailed, err)
	}
	defer os.RemoveAll(staging)

	var total int64
	if info, err := os.Stat(archivePath); err == nil {
		total = info.Size()
	}
	report := func(done int64, stage string) {
		if onProgress == nil {
			return
		}
		onProgress(DownloadProgress{Done: done, Total: total, Stage: stage})
	}
	var done int64
	emit := func(n int64) {
		done += n
		report(done, "extract")
	}
	if strings.HasSuffix(lower, ".zip") {
		if err := extractZip(ctx, archivePath, staging, emit); err != nil {
			return Runtime{}, fmt.Errorf("java: %w: 解压 %s 失败: %w", ErrDownloadFailed, archivePath, err)
		}
	} else {
		if err := extractTarGz(ctx, archivePath, staging, emit); err != nil {
			return Runtime{}, fmt.Errorf("java: %w: 解压 %s 失败: %w", ErrDownloadFailed, archivePath, err)
		}
	}

	root := staging
	if entries, err := os.ReadDir(staging); err == nil && len(entries) == 1 && entries[0].IsDir() {
		root = filepath.Join(staging, entries[0].Name())
	}
	homeRel := homeSubdir
	exe := "java"
	if runtime.GOOS == "windows" {
		exe = "java.exe"
	}
	if homeRel == "" {
		if _, err := os.Stat(filepath.Join(root, "bin", exe)); err == nil {
			homeRel = ""
		} else if _, err := os.Stat(filepath.Join(root, "Contents", "Home", "bin", exe)); err == nil {
			homeRel = filepath.Join("Contents", "Home")
		}
	}
	homeDir := root
	if homeRel != "" {
		homeDir = filepath.Join(root, homeRel)
	}
	if info, err := os.Stat(filepath.Join(homeDir, "bin", exe)); err != nil || info.IsDir() {
		return Runtime{}, fmt.Errorf("java: %w: 归档内未找到 %s", ErrDownloadFailed, filepath.Join(homeSubdir, "bin", exe))
	}
	if err := os.RemoveAll(dest); err != nil {
		return Runtime{}, fmt.Errorf("java: %w: 清理目标目录失败: %w", ErrDownloadFailed, err)
	}
	if err := os.Rename(root, dest); err != nil {
		return Runtime{}, fmt.Errorf("java: %w: 移动 Java 目录失败: %w", ErrDownloadFailed, err)
	}
	javaPath := filepath.Join(dest, homeRel, "bin", exe)
	rt, err := Probe(ctx, javaPath)
	if err != nil {
		os.RemoveAll(dest)
		return Runtime{}, fmt.Errorf("java: %w: 安装后探测失败: %w", ErrDownloadFailed, err)
	}
	report(done, "extract")
	return rt, nil
}

func safeExtractPath(root, name string) (string, error) {
	normalized := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(normalized, "/") || path.IsAbs(normalized) {
		return "", fmt.Errorf("归档条目使用绝对路径: %q", name)
	}
	clean := path.Clean(normalized)
	if clean == "." {
		return root, nil
	}
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("归档条目包含路径穿越: %q", name)
	}
	target := filepath.Join(root, filepath.FromSlash(clean))
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("归档条目逃逸目标目录: %q", name)
	}
	return target, nil
}

func extractZip(ctx context.Context, archivePath, dest string, emit func(int64)) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		target, err := safeExtractPath(dest, f.Name)
		if err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("归档条目是符号链接: %q", f.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		mode := f.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			out.Close()
			return err
		}
		n, copyErr := io.Copy(out, rc)
		rc.Close()
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		emit(n)
	}
	return nil
}

func extractTarGz(ctx context.Context, archivePath, dest string, emit func(int64)) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		target, err := safeExtractPath(dest, hdr.Name)
		if err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(hdr.Mode).Perm()
			if mode == 0 {
				mode = 0o644
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			n, copyErr := io.Copy(out, tr)
			closeErr := out.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			emit(n)
		case tar.TypeSymlink, tar.TypeLink:
			return fmt.Errorf("归档条目是链接: %q", hdr.Name)
		default:
			return fmt.Errorf("归档条目类型不支持: %q", hdr.Name)
		}
	}
}
