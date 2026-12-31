package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/net"
)

// 内置更新源：未配置自定义更新清单地址时，直接读取项目的 GitHub Releases。
const (
	defaultGitHubAPI  = "https://api.github.com"
	defaultGitHubRepo = "NoelOrin/kusa"
)

// githubRelease 是 GitHub Releases API 返回条目的最小子集。
type githubRelease struct {
	TagName     string        `json:"tag_name"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
	Body        string        `json:"body"`
	PublishedAt time.Time     `json:"published_at"`
	Assets      []githubAsset `json:"assets"`
}

// githubAsset 是发布资产；Digest 形如 "sha256:<hex>"。
type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
}

// checkGitHub 通过 GitHub Releases API 检查更新。
//
// stable 渠道取正式发布，dev 渠道取预发布（alpha）；在匹配渠道的最新版本中
// 选择当前平台对应的安装包，并用 GitHub 提供的资产摘要做下载校验。
func (c *Checker) checkGitHub(ctx context.Context, channel, currentVersion string, d *net.Downloader, bus *event.Bus) (Info, error) {
	if strings.TrimSpace(currentVersion) == "" {
		return Info{}, nil
	}
	apiBase := strings.TrimRight(strings.TrimSpace(c.GitHubAPI), "/")
	if apiBase == "" {
		apiBase = defaultGitHubAPI
	}
	repo := strings.TrimSpace(c.GitHubRepo)
	if repo == "" {
		repo = defaultGitHubRepo
	}
	releases, err := fetchGitHubReleases(ctx, githubHTTPClient(d), fmt.Sprintf("%s/repos/%s/releases?per_page=100", apiBase, repo))
	if err != nil {
		return Info{}, err
	}

	var latest *githubRelease
	latestVersion := ""
	for i := range releases {
		r := &releases[i]
		if r.Draft {
			continue
		}
		if channel == ChannelDev {
			if !r.Prerelease {
				continue
			}
		} else if r.Prerelease {
			continue
		}
		version := strings.TrimPrefix(strings.TrimSpace(r.TagName), "v")
		if version == "" {
			continue
		}
		if latest == nil || isNewer(version, latestVersion) {
			latest, latestVersion = r, version
		}
	}
	if latest == nil || !isNewer(latestVersion, currentVersion) {
		return Info{}, nil
	}

	goos, goarch := c.platform()
	assetName := releaseAssetName(latestVersion, goos, goarch)
	if assetName == "" {
		return Info{}, fmt.Errorf("update: 当前平台 %s/%s 不支持自动更新", goos, goarch)
	}
	asset, ok := findAsset(latest.Assets, assetName)
	if !ok {
		return Info{}, fmt.Errorf("update: 版本 %s 未提供 %s/%s 的安装包（%s）", latestVersion, goos, goarch, assetName)
	}
	digest, err := parseAssetDigest(asset.Digest)
	if err != nil {
		return Info{}, fmt.Errorf("update: 版本 %s 的安装包摘要非法: %w: %w", latestVersion, ErrInvalidFeed, err)
	}
	if err := validHTTPURL(asset.BrowserDownloadURL); err != nil {
		return Info{}, fmt.Errorf("update: 版本 %s 的安装包地址非法: %w: %w", latestVersion, ErrInvalidFeed, err)
	}

	var publishedAt int64
	if !latest.PublishedAt.IsZero() {
		publishedAt = latest.PublishedAt.Unix()
	}
	info := Info{
		Version:     latestVersion,
		URL:         asset.BrowserDownloadURL,
		SHA256:      digest,
		Notes:       strings.TrimSpace(latest.Body),
		PublishedAt: publishedAt,
	}
	publishAvailable(bus, info)
	return info, nil
}

// platform 返回当前运行平台；测试可注入 platformOS/platformArch。
func (c *Checker) platform() (string, string) {
	if c.platformOS != "" {
		return c.platformOS, c.platformArch
	}
	return runtime.GOOS, runtime.GOARCH
}

// releaseAssetName 返回某平台发布资产的文件名；未支持平台返回空。
func releaseAssetName(version, goos, goarch string) string {
	ext := map[string]string{"windows": "exe", "darwin": "dmg"}[goos]
	if ext == "" || goarch == "" {
		return ""
	}
	return fmt.Sprintf("kusa-%s-%s-%s.%s", version, goos, goarch, ext)
}

// findAsset 按名称查找发布资产。
func findAsset(assets []githubAsset, name string) (githubAsset, bool) {
	for _, a := range assets {
		if a.Name == name {
			return a, true
		}
	}
	return githubAsset{}, false
}

// parseAssetDigest 解析 "sha256:<hex>" 摘要并返回小写十六进制。
func parseAssetDigest(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "sha256:") {
		return "", fmt.Errorf("需要 sha256 摘要，得到 %q", raw)
	}
	sum := strings.ToLower(strings.TrimPrefix(raw, "sha256:"))
	decoded, err := hex.DecodeString(sum)
	if err != nil || len(decoded) != sha256.Size {
		return "", fmt.Errorf("摘要 %q 格式非法", raw)
	}
	return sum, nil
}

// githubHTTPClient 复用下载器的客户端（含代理配置）；未配置时使用带超时的默认客户端。
func githubHTTPClient(d *net.Downloader) *http.Client {
	if d != nil && d.Client != nil {
		return d.Client
	}
	return &http.Client{Timeout: 30 * time.Second}
}

// fetchGitHubReleases 请求并解析 GitHub Releases 列表。
func fetchGitHubReleases(ctx context.Context, client *http.Client, endpoint string) ([]githubRelease, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("update: 构造 GitHub Releases 请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "kusa")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("update: 请求 GitHub Releases 失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("update: 读取 GitHub Releases 响应失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("update: 获取 GitHub Releases 失败: HTTP %s", resp.Status)
	}
	var releases []githubRelease
	if err := json.Unmarshal(body, &releases); err != nil {
		return nil, fmt.Errorf("update: 解析 GitHub Releases 失败: %w: %w", ErrInvalidFeed, err)
	}
	return releases, nil
}

// publishAvailable 发现新版本时发布 update.available。
func publishAvailable(bus *event.Bus, info Info) {
	if bus == nil {
		return
	}
	bus.Publish(event.TopicUpdateAvailable, event.UpdateAvailable{
		Version:     info.Version,
		URL:         info.URL,
		Notes:       info.Notes,
		PublishedAt: info.PublishedAt,
	})
}
