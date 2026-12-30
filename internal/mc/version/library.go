package version

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// mavenRepoBaseURL 是清单未提供下载地址时的 Maven 仓库根地址。
const mavenRepoBaseURL = "https://libraries.minecraft.net/"

// ResolvedLibrary 是一条已解析的库下载/类路径项。
type ResolvedLibrary struct {
	// Name 是 Maven 坐标；native 带 classifier 后缀。
	Name string
	// Path 是游戏根目录下的落盘路径。
	Path string
	// URL 是原始下载地址，镜像候选由 net/sources 生成。
	URL  string
	SHA1 string
	Size int64
	// Native 表示该项需要解压到 natives 目录，不进 classpath。
	Native bool
	// Classifier 是命中 native 的分类器名；非 native 为空。
	Classifier string
	// Exclude 是 native 解压时排除的条目前缀。
	Exclude []string
	// IsLocal 表示纯本地库，不参与下载与覆盖替换。
	IsLocal bool
}

// NativeOverrideEntry 是 LWJGL 脆弱 native 的替换目标。
type NativeOverrideEntry struct {
	Name string `json:"name"`
	SHA1 string `json:"sha1"`
	Size int64  `json:"size"`
}

// NativeOverrides 是按原 Maven 坐标索引的 native 替换表。
type NativeOverrides struct {
	Replacements map[string]NativeOverrideEntry `json:"replacements"`
}

// LoadNativeOverrides 解析 lwjgl-native-overrides.json 内容。
func LoadNativeOverrides(data []byte) (NativeOverrides, error) {
	var ov NativeOverrides
	if err := json.Unmarshal(data, &ov); err != nil {
		return NativeOverrides{}, fmt.Errorf("version: 解析 native 覆盖表失败: %w: %w", ErrInvalidManifest, err)
	}
	if ov.Replacements == nil {
		ov.Replacements = map[string]NativeOverrideEntry{}
	}
	for _, entry := range ov.Replacements {
		if entry.Name == "" {
			return NativeOverrides{}, fmt.Errorf("version: native 覆盖表缺少目标名称: %w", ErrInvalidManifest)
		}
	}
	return ov, nil
}

// NativeOSKeys 返回清单 natives 映射中有序尝试的系统键。
//
// macOS 规则为 ["osx", "macos"]；末尾的 "darwin" 用于兼容
// 直接以 Go GOOS 为键的旧清单，是同一有序别名表的一部分而非平台特例。
func NativeOSKeys(os string) ([]string, error) {
	switch os {
	case "darwin":
		return []string{"osx", "macos", "darwin"}, nil
	case "windows":
		return []string{"windows"}, nil
	default:
		return nil, fmt.Errorf("version: 不支持的操作系统 %q: %w", os, ErrUnsupportedOS)
	}
}

// nativeClassifierKeys 按平台规则给出有序 classifier 候选。
func nativeClassifierKeys(os, arch string) []string {
	switch os {
	case "darwin":
		if arch == "arm64" {
			return []string{"natives-macos-arm64", "natives-macos", "natives-osx", "natives-macos-patch"}
		}
		return []string{"natives-macos", "natives-osx", "natives-macos-patch"}
	case "windows":
		switch arch {
		case "arm64":
			return []string{"natives-windows-arm64", "natives-windows"}
		case "x64":
			return []string{"natives-windows", "natives-windows-64", "natives-windows-x86"}
		default:
			return []string{"natives-windows", "natives-windows-x86", "natives-windows-32"}
		}
	default:
		return nil
	}
}

// ResolveLibraries 按当前环境过滤清单库，算出主 jar 与 native 的落盘路径和地址。
//
// 主 jar 优先采用自定义 Library.URL，其次 Downloads.Artifact.URL，最后回退官方 Maven 仓库；
// 自定义 URL 下仍保留 artifact 的 SHA1 与 Size。按 Name 去重保序。
func ResolveLibraries(m Manifest, env Environment, root string, ov NativeOverrides) ([]ResolvedLibrary, error) {
	osKeys, err := NativeOSKeys(env.OS)
	if err != nil {
		return nil, err
	}

	resolved := make([]ResolvedLibrary, 0, len(m.Libraries))
	seen := map[string]bool{}
	add := func(lib ResolvedLibrary) {
		if seen[lib.Name] {
			return
		}
		seen[lib.Name] = true
		resolved = append(resolved, lib)
	}

	for _, lib := range m.Libraries {
		if !Allowed(lib.Rules, env) {
			continue
		}
		rel, err := MavenToPath(lib.Name)
		if err != nil {
			return nil, fmt.Errorf("version: 解析库 %q 失败: %w", lib.Name, err)
		}
		slashRel := filepath.ToSlash(rel)
		customBase := strings.TrimRight(lib.URL, "/")
		isLocal := lib.Hint == "local"

		var art *Artifact
		if lib.Downloads != nil {
			art = lib.Downloads.Artifact
		}
		mainPath, err := libraryArtifactPath(root, lib.Name, art)
		if err != nil {
			return nil, fmt.Errorf("version: 库 %q: %w", lib.Name, err)
		}
		mainURL := mavenRepoBaseURL + slashRel
		if art != nil && art.URL != "" {
			mainURL = art.URL
		}
		if customBase != "" {
			mainURL = customBase + "/" + slashRel
		}
		main := ResolvedLibrary{
			Name:    lib.Name,
			Path:    mainPath,
			URL:     mainURL,
			IsLocal: isLocal,
		}
		if art != nil {
			main.SHA1 = art.SHA1
			main.Size = art.Size
		}
		add(main)

		template := ""
		for _, key := range osKeys {
			if v := lib.Natives[key]; v != "" {
				template = v
				break
			}
		}
		if template == "" {
			continue
		}

		classifier, nativeArt := selectClassifier(lib.Downloads, template, env)
		if classifier == "" {
			continue
		}
		nativeName := lib.Name + ":" + classifier
		nativeRel, err := MavenToPath(nativeName)
		if err != nil {
			return nil, fmt.Errorf("version: 解析 native 库 %q 失败: %w", nativeName, err)
		}
		nativeSlashRel := filepath.ToSlash(nativeRel)
		nativePath, err := libraryArtifactPath(root, nativeName, nativeArt)
		if err != nil {
			return nil, fmt.Errorf("version: native 库 %q: %w", nativeName, err)
		}
		nativeURL := mavenRepoBaseURL + nativeSlashRel
		if nativeArt != nil && nativeArt.URL != "" {
			nativeURL = nativeArt.URL
		}
		if customBase != "" {
			nativeURL = customBase + "/" + nativeSlashRel
		}
		native := ResolvedLibrary{
			Name:       nativeName,
			Path:       nativePath,
			URL:        nativeURL,
			Native:     true,
			Classifier: classifier,
			IsLocal:    isLocal,
		}
		if nativeArt != nil {
			native.SHA1 = nativeArt.SHA1
			native.Size = nativeArt.Size
		}
		if lib.Extract != nil {
			native.Exclude = lib.Extract.Exclude
		}
		add(native)
	}

	libs, _ := ApplyOverrides(resolved, ov)
	return libs, nil
}

// libraryArtifactPath 优先采用 downloads.artifact.path，并拒绝越界路径。
func libraryArtifactPath(root, maven string, art *Artifact) (string, error) {
	if art != nil && art.Path != "" {
		clean := filepath.Clean(filepath.FromSlash(art.Path))
		if filepath.IsAbs(clean) {
			return "", fmt.Errorf("artifact 路径越界 %q: %w", art.Path, ErrInvalidManifest)
		}
		librariesRoot := filepath.Join(root, "libraries")
		target := filepath.Join(librariesRoot, clean)
		rel, err := filepath.Rel(librariesRoot, target)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("artifact 路径越界 %q: %w", art.Path, ErrInvalidManifest)
		}
		return target, nil
	}
	return LibraryPath(root, maven)
}

// selectClassifier 先展开 natives 模板，再按有序 classifier 表查找。
func selectClassifier(downloads *LibraryDownloads, template string, env Environment) (string, *Artifact) {
	if downloads == nil || len(downloads.Classifiers) == 0 {
		return "", nil
	}
	candidates := []string{strings.ReplaceAll(template, "${arch}", env.Arch)}
	candidates = append(candidates, nativeClassifierKeys(env.OS, env.Arch)...)
	seen := map[string]bool{}
	for _, name := range candidates {
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if art := downloads.Classifiers[name]; art != nil {
			return name, art
		}
	}
	return "", nil
}

// ApplyOverrides 依据替换表改写 LWJGL native 坐标、URL、SHA1 与大小，
// 并移除与替换目标同名的旧脆弱条目；返回改写后的列表与改写条目数。
func ApplyOverrides(libs []ResolvedLibrary, ov NativeOverrides) ([]ResolvedLibrary, int) {
	if len(ov.Replacements) == 0 {
		return libs, 0
	}

	// 替换目标名集合：仅当替换目标已作为
	// 另一条目存在于清单中时，才移除被替换的脆弱条目。
	replacementNames := map[string]bool{}
	for _, entry := range ov.Replacements {
		replacementNames[entry.Name] = true
	}
	targets := map[string]bool{}
	for _, lib := range libs {
		if replacementNames[lib.Name] {
			targets[lib.Name] = true
		}
	}

	out := make([]ResolvedLibrary, 0, len(libs))
	applied := 0
	for _, lib := range libs {
		if lib.IsLocal {
			out = append(out, lib)
			continue
		}
		entry, ok := lookupOverride(lib, ov)
		if !ok {
			out = append(out, lib)
			continue
		}
		// 替换目标已存在于清单中时，丢弃被替换的脆弱条目。
		if entry.Name != lib.Name && targets[entry.Name] {
			continue
		}
		rel, err := MavenToPath(entry.Name)
		if err != nil {
			out = append(out, lib)
			continue
		}
		if root, ok := libraryRoot(lib.Path); ok {
			lib.Path = filepath.Join(root, "libraries", rel)
		}
		lib.Name = entry.Name
		lib.URL = mavenRepoBaseURL + filepath.ToSlash(rel)
		lib.SHA1 = entry.SHA1
		lib.Size = entry.Size
		applied++
		out = append(out, lib)
	}
	return out, applied
}

// lookupOverride 按带 classifier 的原坐标查替换表。
// 替换表为每个 native classifier 都登记了精确条目。
func lookupOverride(lib ResolvedLibrary, ov NativeOverrides) (NativeOverrideEntry, bool) {
	entry, ok := ov.Replacements[lib.Name]
	return entry, ok
}

// libraryRoot 从库落盘路径还原游戏根目录。
func libraryRoot(path string) (string, bool) {
	marker := string(filepath.Separator) + "libraries" + string(filepath.Separator)
	idx := strings.Index(path, marker)
	if idx < 0 {
		return "", false
	}
	return path[:idx], true
}

// Classpath 返回启动 classpath：客户端 jar 在前，随后是去重后的非 native 库路径。
func Classpath(m Manifest, env Environment, root string, ov NativeOverrides, clientJar string) ([]string, error) {
	libs, err := ResolveLibraries(m, env, root, ov)
	if err != nil {
		return nil, err
	}
	cp := make([]string, 0, len(libs)+1)
	if clientJar != "" {
		cp = append(cp, clientJar)
	}
	for _, lib := range libs {
		if !lib.Native {
			cp = append(cp, lib.Path)
		}
	}
	return cp, nil
}

// sortedKeys 返回映射的有序键，保证解析结果稳定可测。
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
