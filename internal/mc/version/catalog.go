package version

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	dl "github.com/NoelOrin/kusa/internal/net"
	"github.com/NoelOrin/kusa/internal/net/sources"
)

// 清单目录与镜像源地址。
const (
	officialMetaBase = "https://launchermeta.mojang.com"
	manifestListPath = "/mc/game/version_manifest_v2.json"
)

// Fetcher 由 app 注入 net 适配器；version 不自建 HTTP 客户端。
// 相对路径（如 versions/<id>/<id>.json）由注入方按游戏根目录解析。
type Fetcher interface {
	Fetch(ctx context.Context, url string) ([]byte, error)
}

// CatalogOptions 是版本清单目录的构造参数。
type CatalogOptions struct {
	Fetcher        Fetcher
	CacheDir       string // <data>/cache/version；空表示不启用磁盘缓存
	PreferMojang   bool
	DownloadSource string
	Mirrors        []string // 额外镜像根地址（如 https://bmclapi2.bangbang93.com）
	GameRoot       string   // 游戏根目录；为空表示不读取已安装的本地资源索引
}

// Summary 是清单目录中的单个版本条目。
type Summary struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	URL         string `json:"url"`
	SHA1        string `json:"sha1"`
	ReleaseTime string `json:"releaseTime,omitempty"`
}

// ManifestList 是 version_manifest_v2.json 的内容。
type ManifestList struct {
	Latest   map[string]string `json:"latest"`
	Versions []Summary         `json:"versions"`
}

// Catalog 拉取、缓存并解析版本清单目录与继承链。
type Catalog struct {
	fetcher        Fetcher
	cacheDir       string
	preferMojang   bool
	downloadSource string
	mirrors        []string
	gameRoot       string

	mu    sync.Mutex
	list  ManifestList
	stale bool
}

// NewCatalog 构造版本目录；缺少 Fetcher 视为配置错误。
func NewCatalog(opts CatalogOptions) (*Catalog, error) {
	if opts.Fetcher == nil {
		return nil, fmt.Errorf("version: 构造 Catalog 缺少 Fetcher")
	}
	return &Catalog{
		fetcher:        opts.Fetcher,
		cacheDir:       opts.CacheDir,
		preferMojang:   opts.PreferMojang,
		downloadSource: opts.DownloadSource,
		mirrors:        append([]string{}, opts.Mirrors...),
		gameRoot:       opts.GameRoot,
	}, nil
}

// Stale 报告本轮是否因全部源失败而回退了过期缓存。
func (c *Catalog) Stale() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stale
}

// SetDownloadSource 更新版本列表下载源（official 优先官方，其余优先镜像）。
func (c *Catalog) SetDownloadSource(source string) {
	c.downloadSource = source
}

// List 按候选源顺序拉取版本清单目录并缓存；全部失败时回退上次缓存并置 Stale。
func (c *Catalog) List(ctx context.Context) (ManifestList, error) {
	urls := c.manifestListURLs()
	var lastErr error
	for _, u := range urls {
		data, err := c.fetcher.Fetch(ctx, u)
		if err != nil {
			lastErr = err
			continue
		}
		var list ManifestList
		if err := json.Unmarshal(data, &list); err != nil {
			return ManifestList{}, fmt.Errorf("version: 解析版本清单目录 %s 失败: %w: %w", u, ErrInvalidManifest, err)
		}
		if list.Versions == nil {
			return ManifestList{}, fmt.Errorf("version: 版本清单目录 %s 缺少 versions: %w", u, ErrInvalidManifest)
		}
		if err := c.writeCache("manifest.json", data); err != nil {
			return ManifestList{}, err
		}
		c.mu.Lock()
		c.list = list
		c.stale = false
		c.mu.Unlock()
		return list, nil
	}
	if data, err := c.readCache("manifest.json"); err == nil {
		var list ManifestList
		if err := json.Unmarshal(data, &list); err == nil && list.Versions != nil {
			c.mu.Lock()
			c.list = list
			c.stale = true
			c.mu.Unlock()
			return list, nil
		}
	}
	if lastErr == nil {
		lastErr = ErrNotFound
	}
	return ManifestList{}, fmt.Errorf("version: 获取版本清单目录失败: %w: %w", ErrNotFound, lastErr)
}

// Fetch 拉取单个版本的清单并按目录中的 sha1 校验；缺失目录项时取本地版本 JSON。
func (c *Catalog) Fetch(ctx context.Context, id string) (Manifest, error) {
	if id == "" {
		return Manifest{}, fmt.Errorf("version: 版本 id 为空: %w", ErrNotFound)
	}
	c.mu.Lock()
	list := c.list
	c.mu.Unlock()
	var summary Summary
	found := false
	if len(list.Versions) == 0 {
		if fetched, err := c.List(ctx); err == nil {
			list = fetched
		}
	}
	for _, s := range list.Versions {
		if s.ID == id {
			summary = s
			found = true
			break
		}
	}
	urls := []string{"versions/" + id + "/" + id + ".json"}
	if found && summary.URL != "" {
		urls = c.assetOrManifestURLs(summary.URL)
	}

	var (
		lastErr     error
		checksumErr error
	)
	for _, u := range urls {
		data, err := c.fetcher.Fetch(ctx, u)
		if err != nil {
			lastErr = err
			continue
		}
		if !sha1Matches(data, summary.SHA1) {
			checksumErr = fmt.Errorf("%w: 版本 %q 期望 %s", dl.ErrChecksumMismatch, id, summary.SHA1)
			lastErr = checksumErr
			continue
		}
		var m Manifest
		if err := json.Unmarshal(data, &m); err != nil {
			return Manifest{}, fmt.Errorf("version: 解析版本 %q 清单 %s 失败: %w: %w", id, u, ErrInvalidManifest, err)
		}
		if err := c.writeCache(cacheFileName(id)+".json", data); err != nil {
			return Manifest{}, err
		}
		return m, nil
	}
	if data, err := c.readCache(cacheFileName(id) + ".json"); err == nil && sha1Matches(data, summary.SHA1) {
		var m Manifest
		if err := json.Unmarshal(data, &m); err == nil {
			c.mu.Lock()
			c.stale = true
			c.mu.Unlock()
			return m, nil
		}
	}
	if checksumErr != nil {
		return Manifest{}, fmt.Errorf("version: 获取版本 %q 失败: %w: %w", id, ErrNotFound, checksumErr)
	}
	if lastErr == nil {
		lastErr = ErrNotFound
	}
	return Manifest{}, fmt.Errorf("version: 获取版本 %q 失败: %w: %w", id, ErrNotFound, lastErr)
}

// Resolve 拉取 head 并沿 inheritsFrom 合并成完整清单。
func (c *Catalog) Resolve(ctx context.Context, id string) (Manifest, error) {
	head, err := c.Fetch(ctx, id)
	if err != nil {
		return Manifest{}, err
	}
	merged, err := Resolve(head, func(parent string) (Manifest, error) {
		return c.Fetch(ctx, parent)
	})
	if err != nil {
		if errors.Is(err, ErrCycle) {
			return Manifest{}, fmt.Errorf("version: 解析版本 %q 继承链: %w", id, ErrCycle)
		}
		return Manifest{}, fmt.Errorf("version: 解析版本 %q 继承链: %w: %w", id, ErrNotFound, err)
	}
	return merged, nil
}

// AssetIndex 按清单中的 assetIndex 拉取并校验资源索引。
//
// 已安装的本地索引（<游戏根>/assets/indexes/<id>.json）校验通过时直接复用，不联网；
// 全部源失败时回退上次成功拉取的缓存副本。
func (c *Catalog) AssetIndex(ctx context.Context, m Manifest) (AssetIndexData, error) {
	if m.AssetIndex == nil || m.AssetIndex.URL == "" || m.AssetIndex.ID == "" {
		return AssetIndexData{}, fmt.Errorf("version: 版本 %q 缺少资源索引信息: %w", m.ID, ErrNotFound)
	}
	want := m.AssetIndex.SHA1
	if index, ok := loadAssetIndex(c.localAssetIndexPath(m.AssetIndex.ID), want); ok {
		return index, nil
	}
	var (
		lastErr     error
		checksumErr error
	)
	for _, u := range c.assetOrManifestURLs(m.AssetIndex.URL) {
		data, err := c.fetcher.Fetch(ctx, u)
		if err != nil {
			lastErr = err
			continue
		}
		if !sha1Matches(data, want) {
			checksumErr = fmt.Errorf("%w: 资源索引 %q 期望 %s", dl.ErrChecksumMismatch, m.AssetIndex.ID, want)
			lastErr = checksumErr
			continue
		}
		index, err := ParseAssetIndex(data)
		if err != nil {
			return AssetIndexData{}, err
		}
		// 缓存只用于加速后续复用，写失败不影响本次结果。
		_ = c.writeCache(assetIndexCacheName(m.AssetIndex.ID), data)
		return index, nil
	}
	if index, ok := loadAssetIndex(c.cacheAssetIndexPath(m.AssetIndex.ID), want); ok {
		return index, nil
	}
	if checksumErr != nil {
		return AssetIndexData{}, fmt.Errorf("version: 获取资源索引 %q 失败: %w: %w", m.AssetIndex.ID, ErrNotFound, checksumErr)
	}
	if lastErr == nil {
		lastErr = ErrNotFound
	}
	return AssetIndexData{}, fmt.Errorf("version: 获取资源索引 %q 失败: %w: %w", m.AssetIndex.ID, ErrNotFound, lastErr)
}

// localAssetIndexPath 返回已安装版本落盘的资源索引路径；未配置游戏根目录时为空。
func (c *Catalog) localAssetIndexPath(id string) string {
	if c.gameRoot == "" {
		return ""
	}
	return filepath.Join(c.gameRoot, "assets", "indexes", id+".json")
}

// cacheAssetIndexPath 返回 Catalog 缓存目录中的资源索引副本路径。
func (c *Catalog) cacheAssetIndexPath(id string) string {
	if c.cacheDir == "" {
		return ""
	}
	return filepath.Join(c.cacheDir, assetIndexCacheName(id))
}

func assetIndexCacheName(id string) string {
	return "asset-index-" + cacheFileName(id) + ".json"
}

// loadAssetIndex 读取并校验本地资源索引；摘要不符或解析失败视为未命中。
func loadAssetIndex(path, wantSHA1 string) (AssetIndexData, bool) {
	if path == "" {
		return AssetIndexData{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil || !sha1Matches(data, wantSHA1) {
		return AssetIndexData{}, false
	}
	index, err := ParseAssetIndex(data)
	if err != nil {
		return AssetIndexData{}, false
	}
	return index, true
}

// manifestListURLs 用 sources.For 生成清单目录候选地址。
func (c *Catalog) manifestListURLs() []string {
	return c.withMirrors(sources.For(sources.KindManifest, officialMetaBase+manifestListPath, c.prefersOfficial()), manifestListPath)
}

// assetOrManifestURLs 用 sources.For 生成单个清单或资源索引的镜像候选地址。
// 相对路径由注入的 Fetcher 按游戏根目录解析。
func (c *Catalog) assetOrManifestURLs(raw string) []string {
	if raw == "" {
		return nil
	}
	if _, err := url.Parse(raw); err != nil || !strings.Contains(raw, "://") {
		return []string{raw}
	}
	return c.withMirrors(sources.For(sources.KindManifest, raw, c.prefersOfficial()), "")
}

func (c *Catalog) prefersOfficial() bool {
	return c.preferMojang || c.downloadSource == "official"
}

// withMirrors 追加显式镜像并按路径拼出同资源的候选地址，全局去重保序。
func (c *Catalog) withMirrors(generated []string, listPath string) []string {
	out := make([]string, 0, len(generated)+len(c.mirrors))
	seen := map[string]bool{}
	add := func(u string) {
		if u != "" && !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	for _, u := range generated {
		add(u)
	}
	if listPath != "" {
		for _, mirror := range c.mirrors {
			add(strings.TrimRight(mirror, "/") + listPath)
		}
		return out
	}
	for _, u := range generated {
		parsed, err := url.Parse(u)
		if err != nil {
			continue
		}
		for _, mirror := range c.mirrors {
			add(strings.TrimRight(mirror, "/") + parsed.EscapedPath())
		}
	}
	return out
}

func sha1Matches(data []byte, want string) bool {
	if want == "" {
		return true
	}
	sum := sha1.Sum(data)
	return strings.EqualFold(hex.EncodeToString(sum[:]), want)
}

func cacheFileName(id string) string {
	return strings.NewReplacer("/", "_", "\\", "_", "..", "_").Replace(id)
}

// writeCache 用 .tmp + Rename 原子写缓存，中断不留半截文件。
func (c *Catalog) writeCache(name string, data []byte) error {
	if c.cacheDir == "" {
		return nil
	}
	path := filepath.Join(c.cacheDir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("version: 创建缓存目录失败: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("version: 写入缓存 %s 失败: %w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("version: 提交缓存 %s 失败: %w", path, err)
	}
	return nil
}

func (c *Catalog) readCache(name string) ([]byte, error) {
	if c.cacheDir == "" {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(filepath.Join(c.cacheDir, name))
}
