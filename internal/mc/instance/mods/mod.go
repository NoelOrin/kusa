// Package mods 解析 mod jar 元数据并切换启停状态。
//
// 只读取 jar 内的声明式元数据（fabric.mod.json / mcmod.info /
// META-INF/mods.toml），不加载或执行任何 mod 代码。
package mods

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// ModLoader 标识 mod 声明的加载器。
type ModLoader string

const (
	// ModLoaderFabric 是 Fabric 加载器。
	ModLoaderFabric ModLoader = "fabric"
	// ModLoaderForge 是 Forge 加载器。
	ModLoaderForge ModLoader = "forge"
	// ModLoaderNeoForge 是 NeoForge 加载器。
	ModLoaderNeoForge ModLoader = "neoforge"
	// ModLoaderQuilt 是 Quilt 加载器。
	ModLoaderQuilt ModLoader = "quilt"
	// ModLoaderUnknown 表示无法识别的加载器。
	ModLoaderUnknown ModLoader = "unknown"
)

// ModDependency 是 mod 声明的一条依赖。
type ModDependency struct {
	// ModID 是被依赖的 mod id。
	ModID string
	// VersionRange 是版本范围表达式，空表示任意版本。
	VersionRange string
	// Required 表示是否为必需依赖。
	Required bool
	// Side 是生效侧（BOTH/CLIENT/SERVER 等），空表示未声明。
	Side string
}

// ModInfo 是一个 mod 文件解析出的元数据。
type ModInfo struct {
	// FileName 是 mod 文件名（含 .disabled 后缀）。
	FileName string
	// JarPath 是 mod 文件路径。
	JarPath string
	// SHA256 是文件内容的十六进制摘要。
	SHA256 string
	// ModID 是 mod 唯一标识。
	ModID string
	// Name 是展示名。
	Name string
	// Version 是 mod 版本。
	Version string
	// MCVersion 是声明的 Minecraft 版本范围。
	MCVersion string
	// Loader 是加载器类型。
	Loader ModLoader
	// Dependencies 是声明的依赖列表。
	Dependencies []ModDependency
	// Disabled 表示文件是否为 .jar.disabled。
	Disabled bool
}

// ErrNotAMod 表示文件里没有可识别的 mod 元数据。
var ErrNotAMod = errors.New("mods: 非 mod 文件")

// ParseJar 解析单个 mod jar 的元数据并计算文件 SHA256。
func ParseJar(ctx context.Context, path string) (ModInfo, error) {
	if err := ctx.Err(); err != nil {
		return ModInfo{}, fmt.Errorf("mods: 解析已取消: %w", err)
	}
	f, err := os.Open(path)
	if err != nil {
		return ModInfo{}, fmt.Errorf("mods: 打开 %s 失败: %w", path, err)
	}
	defer f.Close()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, f); err != nil {
		return ModInfo{}, fmt.Errorf("mods: 计算 %s 摘要失败: %w", path, err)
	}

	zr, err := zip.OpenReader(path)
	if err != nil {
		return ModInfo{}, fmt.Errorf("mods: 打开 zip %s 失败: %w", path, err)
	}
	defer zr.Close()

	info, err := parseZip(ctx, &zr.Reader)
	if err != nil {
		return ModInfo{}, err
	}
	info.FileName = filepath.Base(path)
	info.JarPath = path
	info.SHA256 = hex.EncodeToString(hasher.Sum(nil))
	info.Disabled = strings.HasSuffix(path, ".disabled")
	return info, nil
}

// parseZip 从 zip 内容解析元数据，并对 META-INF/jars 下钻一层合并依赖。
func parseZip(ctx context.Context, zr *zip.Reader) (ModInfo, error) {
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
	}

	var (
		info ModInfo
		err  error
	)
	switch {
	case files["fabric.mod.json"] != nil:
		info, err = parseFabric(ctx, files["fabric.mod.json"])
	case files["META-INF/mods.toml"] != nil:
		info, err = parseModsToml(ctx, files["META-INF/mods.toml"])
	case files["mcmod.info"] != nil:
		info, err = parseMCModInfo(ctx, files["mcmod.info"])
	default:
		return ModInfo{}, fmt.Errorf("mods: %w", ErrNotAMod)
	}
	if err != nil {
		return ModInfo{}, err
	}

	seen := make(map[ModDependency]bool, len(info.Dependencies))
	for _, dep := range info.Dependencies {
		seen[dep] = true
	}
	for name, f := range files {
		if !strings.HasPrefix(name, "META-INF/jars/") || !strings.HasSuffix(strings.ToLower(name), ".jar") {
			continue
		}
		if err := ctx.Err(); err != nil {
			return ModInfo{}, fmt.Errorf("mods: 解析已取消: %w", err)
		}
		data, err := readZipFile(f)
		if err != nil {
			return ModInfo{}, fmt.Errorf("mods: 读取内嵌 %s 失败: %w", name, err)
		}
		nested, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return ModInfo{}, fmt.Errorf("mods: 打开内嵌 %s 失败: %w", name, err)
		}
		nestedInfo, err := parseZip(ctx, nested)
		if err != nil {
			if errors.Is(err, ErrNotAMod) {
				continue
			}
			return ModInfo{}, fmt.Errorf("mods: 解析内嵌 %s 失败: %w", name, err)
		}
		for _, dep := range nestedInfo.Dependencies {
			if seen[dep] {
				continue
			}
			seen[dep] = true
			info.Dependencies = append(info.Dependencies, dep)
		}
		if info.MCVersion == "" {
			info.MCVersion = nestedInfo.MCVersion
		}
	}
	return info, nil
}

func readZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

type fabricManifest struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Version     string            `json:"version"`
	Depends     map[string]string `json:"depends"`
	Recommends  map[string]string `json:"recommends"`
	Environment string            `json:"environment"`
}

func parseFabric(ctx context.Context, f *zip.File) (ModInfo, error) {
	if err := ctx.Err(); err != nil {
		return ModInfo{}, fmt.Errorf("mods: 解析已取消: %w", err)
	}
	data, err := readZipFile(f)
	if err != nil {
		return ModInfo{}, fmt.Errorf("mods: 读取 fabric.mod.json 失败: %w", err)
	}
	var m fabricManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return ModInfo{}, fmt.Errorf("mods: 解析 fabric.mod.json 失败: %w", err)
	}
	if strings.TrimSpace(m.ID) == "" {
		return ModInfo{}, fmt.Errorf("mods: fabric.mod.json 缺少 id: %w", ErrNotAMod)
	}
	info := ModInfo{
		ModID:   m.ID,
		Name:    m.Name,
		Version: m.Version,
		Loader:  ModLoaderFabric,
	}
	if info.Name == "" {
		info.Name = m.ID
	}
	if v, ok := m.Depends["minecraft"]; ok {
		info.MCVersion = v
	}
	info.Dependencies = append(info.Dependencies, sortedDeps(m.Depends, true)...)
	info.Dependencies = append(info.Dependencies, sortedDeps(m.Recommends, false)...)
	return info, nil
}

func sortedDeps(deps map[string]string, required bool) []ModDependency {
	if len(deps) == 0 {
		return nil
	}
	keys := make([]string, 0, len(deps))
	for k := range deps {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]ModDependency, 0, len(keys))
	for _, k := range keys {
		out = append(out, ModDependency{ModID: k, VersionRange: deps[k], Required: required})
	}
	return out
}

type mcModEntry struct {
	ModID          string   `json:"modid"`
	Name           string   `json:"name"`
	Version        string   `json:"version"`
	MCVersion      string   `json:"mcversion"`
	Dependencies   []string `json:"dependencies"`
	ClientSideOnly bool     `json:"clientSideOnly"`
	ServerSideOnly bool     `json:"serverSideOnly"`
}

func parseMCModInfo(ctx context.Context, f *zip.File) (ModInfo, error) {
	if err := ctx.Err(); err != nil {
		return ModInfo{}, fmt.Errorf("mods: 解析已取消: %w", err)
	}
	data, err := readZipFile(f)
	if err != nil {
		return ModInfo{}, fmt.Errorf("mods: 读取 mcmod.info 失败: %w", err)
	}
	var entries []mcModEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		var single mcModEntry
		if err2 := json.Unmarshal(data, &single); err2 == nil && single.ModID != "" {
			entries = []mcModEntry{single}
		} else {
			var wrapped struct {
				ModList []mcModEntry `json:"modList"`
			}
			if err3 := json.Unmarshal(data, &wrapped); err3 != nil || len(wrapped.ModList) == 0 {
				return ModInfo{}, fmt.Errorf("mods: 解析 mcmod.info 失败: %w", err)
			}
			entries = wrapped.ModList
		}
	}
	if len(entries) == 0 || strings.TrimSpace(entries[0].ModID) == "" {
		return ModInfo{}, fmt.Errorf("mods: mcmod.info 缺少 modid: %w", ErrNotAMod)
	}
	e := entries[0]
	info := ModInfo{
		ModID:     e.ModID,
		Name:      e.Name,
		Version:   e.Version,
		MCVersion: e.MCVersion,
		Loader:    ModLoaderForge,
	}
	if info.Name == "" {
		info.Name = e.ModID
	}
	for _, raw := range e.Dependencies {
		if dep, ok := parseLegacyDependency(raw); ok {
			info.Dependencies = append(info.Dependencies, dep)
		}
	}
	return info, nil
}

// parseLegacyDependency 解析 Forge 1.12 风格的依赖串，如 required-after:forge@[14.23,)。
func parseLegacyDependency(raw string) (ModDependency, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ModDependency{}, false
	}
	prefix := ""
	rest := raw
	if i := strings.IndexByte(raw, ':'); i >= 0 {
		prefix = strings.TrimSpace(raw[:i])
		rest = strings.TrimSpace(raw[i+1:])
	}
	modID := rest
	versionRange := ""
	if i := strings.IndexByte(rest, '@'); i >= 0 {
		modID = strings.TrimSpace(rest[:i])
		versionRange = strings.TrimSpace(rest[i+1:])
	}
	if modID == "" {
		return ModDependency{}, false
	}
	required := prefix == "" || strings.Contains(prefix, "required")
	side := ""
	switch {
	case strings.Contains(prefix, "client"):
		side = "CLIENT"
	case strings.Contains(prefix, "server"):
		side = "SERVER"
	}
	return ModDependency{ModID: modID, VersionRange: versionRange, Required: required, Side: side}, true
}

type tomlDoc struct {
	ModLoader    string               `toml:"modLoader"`
	Mods         []tomlMod            `toml:"mods"`
	Dependencies map[string][]tomlDep `toml:"dependencies"`
}

type tomlMod struct {
	ModID       string `toml:"modId"`
	Version     string `toml:"version"`
	DisplayName string `toml:"displayName"`
}

type tomlDep struct {
	ModID        string `toml:"modId"`
	Mandatory    bool   `toml:"mandatory"`
	VersionRange string `toml:"versionRange"`
	Side         string `toml:"side"`
}

func parseModsToml(ctx context.Context, f *zip.File) (ModInfo, error) {
	if err := ctx.Err(); err != nil {
		return ModInfo{}, fmt.Errorf("mods: 解析已取消: %w", err)
	}
	data, err := readZipFile(f)
	if err != nil {
		return ModInfo{}, fmt.Errorf("mods: 读取 mods.toml 失败: %w", err)
	}
	var doc tomlDoc
	if err := toml.Unmarshal(data, &doc); err != nil {
		return ModInfo{}, fmt.Errorf("mods: 解析 mods.toml 失败: %w", err)
	}
	if len(doc.Mods) == 0 || strings.TrimSpace(doc.Mods[0].ModID) == "" {
		return ModInfo{}, fmt.Errorf("mods: mods.toml 缺少 modId: %w", ErrNotAMod)
	}
	m := doc.Mods[0]
	info := ModInfo{
		ModID:   m.ModID,
		Name:    m.DisplayName,
		Version: m.Version,
		Loader:  ModLoaderForge,
	}
	if info.Name == "" {
		info.Name = m.ModID
	}
	for _, dep := range doc.Dependencies[m.ModID] {
		if dep.ModID == "" {
			continue
		}
		if dep.ModID == "minecraft" && info.MCVersion == "" {
			info.MCVersion = dep.VersionRange
		}
		if strings.EqualFold(dep.ModID, "neoforge") {
			info.Loader = ModLoaderNeoForge
		}
		info.Dependencies = append(info.Dependencies, ModDependency{
			ModID:        dep.ModID,
			VersionRange: dep.VersionRange,
			Required:     dep.Mandatory,
			Side:         dep.Side,
		})
	}
	return info, nil
}

// FileError 是扫描时单个 mod 文件解析失败的记录，保留文件名供界面展示。
type FileError struct {
	// FileName 是失败的 mod 文件名（含 .disabled 后缀）。
	FileName string
	// Err 是解析失败的原因。
	Err error
}

// Error 返回带文件名的错误描述。
func (e FileError) Error() string { return fmt.Sprintf("mods: %s: %v", e.FileName, e.Err) }

// Unwrap 暴露底层错误，供 errors.Is/As 判断。
func (e FileError) Unwrap() error { return e.Err }

// ScanDir 扫描目录下的 .jar 与 .jar.disabled 文件。
//
// 单个文件解析失败会进入 errs 而不阻断其余文件；fatal error 仅用于读取目录失败或取消。
func ScanDir(ctx context.Context, modsDir string) ([]ModInfo, []FileError, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, fmt.Errorf("mods: 扫描已取消: %w", err)
	}
	entries, err := os.ReadDir(modsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, fmt.Errorf("mods: 读取 mod 目录 %s 失败: %w", modsDir, err)
	}
	var (
		out  []ModInfo
		errs []FileError
	)
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return out, errs, fmt.Errorf("mods: 扫描已取消: %w", err)
		}
		if e.IsDir() {
			continue
		}
		name := e.Name()
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".jar") && !strings.HasSuffix(lower, ".jar.disabled") {
			continue
		}
		path := filepath.Join(modsDir, name)
		info, err := ParseJar(ctx, path)
		if err != nil {
			errs = append(errs, FileError{FileName: name, Err: err})
			continue
		}
		out = append(out, info)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].FileName < out[b].FileName })
	return out, errs, nil
}

// SetEnabled 通过增删 .disabled 后缀切换 mod 启停，返回切换后的路径。
//
// 若目标后缀文件已存在则报错，避免覆盖另一个文件。
func SetEnabled(ctx context.Context, path string, enabled bool) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("mods: 切换启停已取消: %w", err)
	}
	base := path
	disabled := strings.HasSuffix(strings.ToLower(base), ".disabled")
	if disabled {
		base = base[:len(base)-len(".disabled")]
	}
	if !strings.HasSuffix(strings.ToLower(base), ".jar") {
		return "", fmt.Errorf("mods: 非 mod 文件 %q: %w", path, ErrNotAMod)
	}
	target := base
	if !enabled {
		target = base + ".disabled"
	}
	if disabled == !enabled {
		return path, nil
	}
	if _, err := os.Stat(target); err == nil {
		return "", fmt.Errorf("mods: 目标文件已存在: %s", target)
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("mods: 检查目标 %s 失败: %w", target, err)
	}
	if err := os.Rename(path, target); err != nil {
		return "", fmt.Errorf("mods: 切换启停失败: %w", err)
	}
	return target, nil
}
