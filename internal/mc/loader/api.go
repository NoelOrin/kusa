package loader

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/NoelOrin/kusa/internal/config"
)

// Fetcher 由 app 注入网络适配器；本包不自建下载器、不 import net。
type Fetcher interface {
	// Fetch 获取 url 的完整响应体。
	Fetch(ctx context.Context, url string) ([]byte, error)
}

// Entry 是加载器版本列表中的一个条目。
type Entry struct {
	Kind        Kind
	GameVersion string
	Version     string
	// ReleaseType 取值 stable / beta / alpha / snapshot。
	ReleaseType string
	URL         string
	SHA1        string
	Size        int64
	// RequiredForgeVersion / RequiredNeoForgeVersion 仅 OptiFine 使用。
	RequiredForgeVersion    string
	RequiredNeoForgeVersion string
	// InstallerJarURL 是 Forge/NeoForge/OptiFine/LiteLoader 的安装器或产物地址。
	InstallerJarURL string
	LabelKey        string
	LabelArgs       map[string]string
	// ReleaseTime 是 RFC3339 时间；无发布时间时为空。
	ReleaseTime string
	// FileName 是 OptiFine/LiteLoader 的原始文件名。
	FileName string
	// Branch 是 Forge 版本分支；空表示无分支。
	Branch string
	// Recommended 表示官方标记的推荐版本（Forge）。
	Recommended bool
	// DisplayName 是社区展示名（OptiFine/LabyMod）。
	DisplayName string
	// Category 是 Forge 产物类别：installer / universal / client。
	Category string
	// APIName 是 NeoForge 的原始 API 版本名（如 1.20.1-47.1.99）。
	APIName string
	// PackageName 是 NeoForge 的 Maven 包名：neoforge 或 forge。
	PackageName string
}

// Artifact 是交给 install 下载的附加产物。
type Artifact struct {
	URL     string
	Mirrors []string
	Dest    string
	SHA1    string
	Size    int64
}

// InstallerStep 是以 Java 执行官方安装器的一步。
type InstallerStep struct {
	Jar Artifact
	// Args 如 ["--installClient", "<gameDir>"]。
	Args []string
	// WorkDir 是安装器进程工作目录。
	WorkDir string
	// ExpectManifest 是安装器应生成的 <id>.json 路径。
	ExpectManifest string
}

// Profile 是一次加载器解析的产物，由 install 消费。
type Profile struct {
	Kind          Kind
	VersionID     string
	GameVersion   string
	LoaderVersion string
	// ManifestJSON 是可直接 version.Merge 的 JSON；安装器型为 nil。
	ManifestJSON []byte
	// Artifacts 是安装器 jar 等附加下载，交给 install 转成下载任务。
	Artifacts []Artifact
	// Steps 是按顺序执行的安装器步骤。
	Steps []InstallerStep
}

// ResolveOptions 是解析时由 app 注入的路径。
type ResolveOptions struct {
	// GameDir 是安装器工作目录（<data>/game）。
	GameDir string
	// JavaPath 是执行安装器使用的 Java 可执行文件。
	JavaPath string
	// CacheDir 是加载器安装器缓存目录（<data>/cache/loaders）。
	CacheDir string
}

// Resolver 是单一加载器的版本列表与解析实现。
type Resolver interface {
	Kind() Kind
	Versions(ctx context.Context, gameVersion string) ([]Entry, error)
	Resolve(ctx context.Context, spec Spec, opts ResolveOptions) (Profile, error)
}

// Registry 聚合七种加载器 Resolver，并提供版本列表缓存。
type Registry struct {
	resolvers map[Kind]Resolver
	// CacheDir 是版本列表缓存目录（<data>/cache/loaders）；空表示不落盘缓存。
	CacheDir string
	// fetcher / preferMojang 供独立的安装器列表接口使用。
	fetcher      Fetcher
	preferMojang bool
}

// NewRegistry 构造加载器注册表。
func NewRegistry(fetcher Fetcher, cfg config.Launcher) *Registry {
	e := env{fetcher: fetcher, preferMojang: cfg.PreferMojang}
	r := &Registry{
		resolvers:    make(map[Kind]Resolver, 7),
		fetcher:      fetcher,
		preferMojang: cfg.PreferMojang,
	}
	r.resolvers[Fabric] = &fabricResolver{env: e}
	r.resolvers[LegacyFabric] = &fabricResolver{env: e, legacy: true}
	r.resolvers[Forge] = &forgeResolver{env: e}
	r.resolvers[NeoForge] = &neoForgeResolver{env: e}
	r.resolvers[OptiFine] = &optifineResolver{env: e}
	r.resolvers[LiteLoader] = &liteloaderResolver{env: e}
	r.resolvers[LabyMod] = &labymodResolver{env: e}
	return r
}

// Resolver 返回指定加载器的解析器；Quilt 与未知类型返回 ErrUnsupported。
func (r *Registry) Resolver(kind Kind) (Resolver, error) {
	resolver, ok := r.resolvers[kind]
	if !ok {
		return nil, fmt.Errorf("loader: %s 不支持版本解析: %w", kind, ErrUnsupported)
	}
	return resolver, nil
}

// Versions 返回指定加载器与游戏版本的版本列表。
//
// 命中缓存（TTL 30 分钟）时直接返回；上游失败不覆盖已有缓存。
func (r *Registry) Versions(ctx context.Context, kind Kind, gameVersion string) ([]Entry, error) {
	resolver, err := r.Resolver(kind)
	if err != nil {
		return nil, err
	}
	if r.CacheDir != "" {
		if entries, ok := readCache(r.CacheDir, kind, gameVersion, time.Now()); ok {
			return entries, nil
		}
	}
	entries, err := resolver.Versions(ctx, gameVersion)
	if err != nil {
		return nil, err
	}
	if r.CacheDir != "" {
		// 缓存只是加速手段，写失败不影响本次结果。
		_ = writeCache(r.CacheDir, kind, gameVersion, entries)
	}
	return entries, nil
}

// Resolve 解析指定加载器请求并生成 Profile。
func (r *Registry) Resolve(ctx context.Context, spec Spec, opts ResolveOptions) (Profile, error) {
	resolver, err := r.Resolver(spec.Kind)
	if err != nil {
		return Profile{}, err
	}
	return resolver.Resolve(ctx, spec, opts)
}

// env 是各 Resolver 共享的下载环境与源优先级。
type env struct {
	fetcher      Fetcher
	preferMojang bool
}

// sourceGroup 是一组必须全部成功的 URL；同一组内的 URL 共同构成一个数据源。
type sourceGroup struct {
	official bool
	urls     []string
}

// fetchGroups 按 PreferMojang 决定的顺序尝试官方源与镜像源。
//
// 同一组的 URL 全部成功才算成功，否则切换下一组；全失败返回最后一条错误。
func (e env) fetchGroups(ctx context.Context, official, mirror []string) ([][]byte, bool, error) {
	var groups []sourceGroup
	appendGroup := func(isOfficial bool, urls []string) {
		if len(urls) > 0 {
			groups = append(groups, sourceGroup{official: isOfficial, urls: urls})
		}
	}
	if e.preferMojang {
		appendGroup(true, official)
		appendGroup(false, mirror)
	} else {
		appendGroup(false, mirror)
		appendGroup(true, official)
	}

	var lastErr error
	for _, group := range groups {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		results := make([][]byte, 0, len(group.urls))
		ok := true
		for _, url := range group.urls {
			data, err := e.fetcher.Fetch(ctx, url)
			if err != nil {
				if ctxErr := ctx.Err(); ctxErr != nil {
					return nil, false, ctxErr
				}
				lastErr = fmt.Errorf("loader: 从 %s 获取失败: %w", url, err)
				ok = false
				break
			}
			results = append(results, data)
		}
		if ok {
			return results, group.official, nil
		}
	}
	if lastErr == nil {
		lastErr = errors.New("loader: 没有可用的下载源")
	}
	return nil, false, lastErr
}

// chooseSource 按 PreferMojang 返回主地址与备选地址。
func chooseSource(preferMojang bool, officialURL, mirrorURL string) (string, []string) {
	var primary string
	var other string
	if preferMojang {
		primary, other = officialURL, mirrorURL
	} else {
		primary, other = mirrorURL, officialURL
	}
	if other == "" || other == primary {
		return primary, nil
	}
	return primary, []string{other}
}

// selectDefaultEntry 选择默认版本：第一个稳定版，否则第一个条目。
func selectDefaultEntry(entries []Entry) Entry {
	for _, entry := range entries {
		if entry.ReleaseType == "stable" {
			return entry
		}
	}
	return entries[0]
}

// directProfile 校验直出型版本清单并生成 Profile。
func directProfile(spec Spec, data []byte) (Profile, error) {
	if _, err := validateManifest(data, spec.GameVersion); err != nil {
		return Profile{}, err
	}
	id := spec.VersionID()
	normalized, err := rewriteManifestID(data, id)
	if err != nil {
		return Profile{}, err
	}
	return Profile{
		Kind:          spec.Kind,
		VersionID:     id,
		GameVersion:   spec.GameVersion,
		LoaderVersion: spec.LoaderVersion,
		ManifestJSON:  normalized,
	}, nil
}

// manifestHead 是版本清单用于校验的头部字段。
type manifestHead struct {
	ID           string `json:"id"`
	InheritsFrom string `json:"inheritsFrom"`
	MainClass    string `json:"mainClass"`
}

// validateManifest 校验版本清单的 id、inheritsFrom 与 mainClass。
// gameVersion 为空时不校验 inheritsFrom。
func validateManifest(data []byte, gameVersion string) (manifestHead, error) {
	var head manifestHead
	if err := json.Unmarshal(data, &head); err != nil {
		return head, fmt.Errorf("loader: 解析版本清单失败: %w", errors.Join(ErrInvalidProfile, err))
	}
	if strings.TrimSpace(head.ID) == "" {
		return head, fmt.Errorf("loader: 版本清单缺少 id: %w", ErrInvalidProfile)
	}
	if head.InheritsFrom != "" && gameVersion != "" && head.InheritsFrom != gameVersion {
		return head, fmt.Errorf("loader: 版本清单 inheritsFrom=%q 与游戏版本 %q 不一致: %w", head.InheritsFrom, gameVersion, ErrInvalidProfile)
	}
	if strings.TrimSpace(head.MainClass) == "" {
		return head, fmt.Errorf("loader: 版本清单缺少 mainClass: %w", ErrInvalidProfile)
	}
	return head, nil
}

// rewriteManifestID 把版本清单的 id 统一为 Profile 的权威 id。
func rewriteManifestID(data []byte, id string) ([]byte, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("loader: 解析版本清单失败: %w", errors.Join(ErrInvalidProfile, err))
	}
	idJSON, err := json.Marshal(id)
	if err != nil {
		return nil, fmt.Errorf("loader: 序列化版本清单 id 失败: %w", err)
	}
	current, _ := json.Marshal(doc["id"])
	if string(current) == string(idJSON) {
		return data, nil
	}
	doc["id"] = idJSON
	out, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("loader: 序列化版本清单失败: %w", err)
	}
	return out, nil
}

// normalizeGameVersion 去掉带点时末尾的 .0（如 1.8.0 -> 1.8）。
func normalizeGameVersion(version string) string {
	if strings.HasSuffix(version, ".0") && strings.Count(version, ".") >= 2 {
		return version[:len(version)-2]
	}
	return version
}

// gameAtLeast 判断游戏版本是否不低于 target（按点分数字段比较）。
func gameAtLeast(gameVersion, target string) bool {
	a := parseVersionParts(gameVersion)
	b := parseVersionParts(target)
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return true
}

// compareVersionStrings 比较两个版本字符串（数字段优先，原始串兜底）。
func compareVersionStrings(a, b string) int {
	pa := parseVersionParts(a)
	pb := parseVersionParts(b)
	for i := range pa {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	return strings.Compare(a, b)
}

// parseVersionParts 解析版本号最多四个数字段；非数字前缀按 0 处理。
func parseVersionParts(version string) [4]int {
	var out [4]int
	cut := version
	if idx := strings.IndexAny(cut, "-+ "); idx >= 0 {
		cut = cut[:idx]
	}
	parts := strings.Split(cut, ".")
	for i := 0; i < len(parts) && i < len(out); i++ {
		digits := parts[i]
		j := 0
		for j < len(digits) && digits[j] >= '0' && digits[j] <= '9' {
			j++
		}
		if j > 0 {
			out[i], _ = strconv.Atoi(digits[:j])
		}
	}
	return out
}

// safeName 把版本号等转为可安全用作文件名的字符串。
func safeName(name string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|', ' ':
			return '_'
		}
		return r
	}, name)
}

// cachePath 返回版本列表缓存文件路径。
func cachePath(dir string, kind Kind, gameVersion string) string {
	return filepath.Join(dir, safeName(string(kind))+"-"+safeName(gameVersion)+".json")
}
