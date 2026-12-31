// Package update 负责启动器更新检查、更新包下载与公告拉取。
//
// 更新源可以是可配置的 JSON 清单（下载复用 net.Downloader），也可以在未配置时
// 直接读取项目 GitHub Releases（内置源）。发现更高版本时经 event.Bus 发布
// update.available。公告源未配置是正常状态，返回 ErrNotConfigured 由调用方静默跳过。
package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/mod/semver"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/log"
	"github.com/NoelOrin/kusa/internal/net"
)

// 更新渠道取值。
const (
	ChannelStable = "stable"
	ChannelDev    = "dev"
)

var (
	// ErrNotConfigured 表示未配置公告源；这是正常状态。
	ErrNotConfigured = errors.New("update: 未配置更新源")
	// ErrInvalidFeed 表示更新清单字段缺失或非法。
	ErrInvalidFeed = errors.New("update: 更新清单无效")
	// ErrSignature 表示更新清单签名校验失败。
	ErrSignature = errors.New("update: 更新清单签名校验失败")
)

// Info 是一次更新检查得到的版本信息。
type Info struct {
	// Version 是新版本号。
	Version string `json:"version"`
	// URL 是更新包下载地址。
	URL string `json:"url"`
	// SHA256 是更新包十六进制摘要，用于下载后校验。
	SHA256 string `json:"sha256"`
	// Notes 是更新说明。
	Notes string `json:"notes,omitempty"`
	// PublishedAt 是发布时间（Unix 秒）。
	PublishedAt int64 `json:"publishedAt"`
	// Mandatory 表示是否强制更新。
	Mandatory bool `json:"mandatory,omitempty"`
}

// feedDocument 是更新清单的磁盘格式。
type feedDocument struct {
	Version     string `json:"version"`
	URL         string `json:"url"`
	SHA256      string `json:"sha256"`
	Notes       string `json:"notes,omitempty"`
	PublishedAt int64  `json:"publishedAt"`
	Mandatory   bool   `json:"mandatory,omitempty"`
	// Signature 是可选 Ed25519 签名（标准 base64）；配置公钥时必填。
	Signature string `json:"signature,omitempty"`
}

// signingPayload 返回签名对象：去掉 signature 字段后按固定字段顺序编码的紧凑 JSON。
// 签名端必须用同样的结构序列化后签名。
func signingPayload(doc feedDocument) []byte {
	doc.Signature = ""
	data, _ := json.Marshal(doc)
	return data
}

// Checker 执行更新检查与更新包应用。
type Checker struct {
	// Bus 是事件总线；发现新版本时发布 update.available。
	Bus *event.Bus
	// Downloader 是共享下载器。
	Downloader *net.Downloader
	// CacheDir 是缓存根目录（<DataDir>/cache）。
	CacheDir string
	// Source 是稳定版更新清单地址；空表示使用内置 GitHub Releases 源。
	Source string
	// DevSource 是开发版更新清单地址；空表示使用内置 GitHub Releases 源。
	DevSource string
	// GitHubAPI 是内置 GitHub Releases 源的 API 根地址；空使用 https://api.github.com。
	GitHubAPI string
	// GitHubRepo 是内置 GitHub Releases 源对应的 owner/repo；空使用 NoelOrin/kusa。
	GitHubRepo string
	// Channel 是当前更新渠道：stable（默认）或 dev。
	Channel string
	// PublicKey 是 Ed25519 公钥（标准 base64）；空表示不验签。
	PublicKey string
	// CurrentVersion 是当前运行版本，由 app 注入。
	CurrentVersion string
	// Launch 在更新包下载并校验通过后被调用，由 app 注入平台脱离进程能力。
	Launch func(ctx context.Context, path string) error
	// Log 是可选的结构化日志器。
	Log *slog.Logger

	mu sync.RWMutex
	// platformOS/platformArch 为测试注入当前平台；空时取 runtime.GOOS/GOARCH。
	platformOS, platformArch string
}

// ShouldAutoCheck 返回启动时是否应自动检查更新。
// 内置 GitHub 源是默认回退源，因此只要当前版本可比较就应检查；未注入版本号（开发构建）时跳过。
func (c *Checker) ShouldAutoCheck() bool {
	return c != nil && strings.TrimSpace(c.CurrentVersion) != ""
}

// Configure 并发安全地更新更新源、渠道、公钥与当前版本。
func (c *Checker) Configure(source, devSource, channel, publicKey, currentVersion string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Source = source
	c.DevSource = devSource
	c.Channel = channel
	c.PublicKey = publicKey
	c.CurrentVersion = currentVersion
}

// snapshot 读取一次检查所需的字段快照，避免与运行时配置更新竞争。
func (c *Checker) snapshot() (source, channel, publicKey, currentVersion string, d *net.Downloader, bus *event.Bus, cacheDir string, logger *slog.Logger) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	source, channel = c.Source, ChannelStable
	if c.Channel == ChannelDev {
		source, channel = c.DevSource, ChannelDev
	}
	return source, channel, c.PublicKey, c.CurrentVersion, c.Downloader, c.Bus, c.CacheDir, log.OrDiscard(c.Log)
}

// NewChecker 构造更新检查器；CurrentVersion、PublicKey 与 Launch 由 app 后续注入。
func NewChecker(bus *event.Bus, d *net.Downloader, cacheDir, source string) *Checker {
	return &Checker{Bus: bus, Downloader: d, CacheDir: cacheDir, Source: source}
}

// Check 拉取清单，发现更高版本时发布 update.available 并返回该版本信息。
//
// 未配置自定义更新源时使用内置 GitHub Releases 源；没有更高版本返回零值 Info 且不发布事件。
func (c *Checker) Check(ctx context.Context) (Info, error) {
	return c.CheckChannel(ctx, "")
}

// CheckChannel 按指定渠道拉取清单并检查更新；channel 为空按当前配置渠道。
//
// 该渠道未配置自定义清单地址时回退到内置 GitHub Releases 源。
func (c *Checker) CheckChannel(ctx context.Context, channel string) (Info, error) {
	source, currentChannel, publicKey, currentVersion, d, bus, cacheDir, logger := c.snapshot()
	if channel == "" {
		channel = currentChannel
	} else if channel != currentChannel {
		c.mu.RLock()
		switch channel {
		case ChannelDev:
			source = c.DevSource
		default:
			channel = ChannelStable
			source = c.Source
		}
		c.mu.RUnlock()
	}
	if d == nil {
		return Info{}, fmt.Errorf("update: 缺少下载器")
	}
	if err := ctx.Err(); err != nil {
		return Info{}, fmt.Errorf("update: 检查已取消: %w", err)
	}
	if strings.TrimSpace(source) == "" {
		info, err := c.checkGitHub(ctx, channel, currentVersion, d, bus)
		if err != nil {
			logger.Warn("检查 GitHub 更新源失败", "channel", channel, log.KeyErr, err)
		}
		return info, err
	}

	doc, err := c.fetchFeed(ctx, d, cacheDir, channel, source)
	if err != nil {
		logger.Warn("获取更新清单失败", "channel", channel, log.KeySource, source, log.KeyErr, err)
		return Info{}, err
	}
	if err := verifyDoc(publicKey, doc); err != nil {
		logger.Warn("更新清单校验失败", "channel", channel, log.KeyErr, err)
		return Info{}, err
	}
	if currentVersion != "" && !isNewer(doc.Version, currentVersion) {
		return Info{}, nil
	}

	info := Info{
		Version:     doc.Version,
		URL:         doc.URL,
		SHA256:      strings.ToLower(doc.SHA256),
		Notes:       doc.Notes,
		PublishedAt: doc.PublishedAt,
		Mandatory:   doc.Mandatory,
	}
	publishAvailable(bus, info)
	logger.Info("发现可用更新", "channel", channel, "version", info.Version)
	return info, nil
}

// fetchFeed 用共享下载器把清单拉到 cache/update/feed.json 后解析。
func (c *Checker) fetchFeed(ctx context.Context, d *net.Downloader, cacheDir, channel, source string) (feedDocument, error) {
	dest := filepath.Join(cacheDir, "update", "feed-"+channel+".json")
	task := net.Task{URL: source, Sources: []string{source}, Dest: dest}
	if err := d.Download(ctx, task); err != nil {
		return feedDocument{}, fmt.Errorf("update: 获取更新清单失败: %w", err)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		return feedDocument{}, fmt.Errorf("update: 读取更新清单失败: %w", err)
	}
	var doc feedDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		return feedDocument{}, fmt.Errorf("update: 解析更新清单失败: %w: %w", ErrInvalidFeed, err)
	}
	return doc, nil
}

// verifyDoc 校验清单字段、摘要格式与可选签名。
func verifyDoc(publicKey string, doc feedDocument) error {
	if strings.TrimSpace(doc.Version) == "" {
		return fmt.Errorf("update: 清单缺少 version: %w", ErrInvalidFeed)
	}
	if err := validHTTPURL(doc.URL); err != nil {
		return fmt.Errorf("update: 清单 url 非法: %w: %w", ErrInvalidFeed, err)
	}
	if _, err := hex.DecodeString(doc.SHA256); err != nil || len(doc.SHA256) != sha256.Size*2 {
		return fmt.Errorf("update: 清单 sha256 %q 非法: %w", doc.SHA256, ErrInvalidFeed)
	}
	if strings.TrimSpace(publicKey) != "" {
		if err := verifySignature(publicKey, doc); err != nil {
			return err
		}
	}
	return nil
}

// verifySignature 用 Ed25519 公钥验证清单签名。
func verifySignature(publicKey string, doc feedDocument) error {
	pub, err := decodeBase64Key(publicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return fmt.Errorf("update: 更新公钥非法: %w", ErrInvalidFeed)
	}
	if strings.TrimSpace(doc.Signature) == "" {
		return fmt.Errorf("update: 清单缺少签名: %w", ErrSignature)
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(doc.Signature))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return fmt.Errorf("update: 签名格式非法: %w", ErrSignature)
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), signingPayload(doc), sig) {
		return fmt.Errorf("update: 签名不匹配: %w", ErrSignature)
	}
	return nil
}

// decodeBase64Key 解析标准 base64（容忍换行与无填充）的密钥字节。
func decodeBase64Key(raw string) ([]byte, error) {
	cleaned := strings.Join(strings.Fields(raw), "")
	if data, err := base64.StdEncoding.DecodeString(cleaned); err == nil {
		return data, nil
	}
	return base64.RawStdEncoding.DecodeString(strings.TrimRight(cleaned, "="))
}

// ApplyProgress 描述一次更新应用过程中的只读进度。
type ApplyProgress struct {
	// Stage 取值为 event.UpdateStage* 常量。
	Stage string
	// Done 与 Total 是下载字节进度；Total 为 0 表示大小未知。
	Done, Total int64
	// SpeedBPS 是下载速度（字节/秒）。
	SpeedBPS float64
}

// Apply 下载并校验更新包，再经注入的 Launch 启动安装器。
func (c *Checker) Apply(ctx context.Context, info Info) error {
	return c.ApplyWithProgress(ctx, info, nil)
}

// ApplyWithProgress 同 Apply，并在各阶段经 onProgress 报告进度，
// 同时向事件总线发布 update.progress。
func (c *Checker) ApplyWithProgress(ctx context.Context, info Info, onProgress func(ApplyProgress)) (err error) {
	_, _, _, _, d, bus, cacheDir, logger := c.snapshot()
	defer func() {
		if err != nil {
			logger.Warn("应用更新失败", "version", info.Version, log.KeyErr, err)
		} else {
			logger.Info("更新安装器已启动", "version", info.Version)
		}
	}()
	if d == nil {
		return fmt.Errorf("update: 缺少下载器")
	}
	if strings.TrimSpace(info.Version) == "" {
		return fmt.Errorf("update: 更新版本为空: %w", ErrInvalidFeed)
	}
	if err := validHTTPURL(info.URL); err != nil {
		return fmt.Errorf("update: 更新包地址非法: %w: %w", ErrInvalidFeed, err)
	}
	if _, err := hex.DecodeString(info.SHA256); err != nil || len(info.SHA256) != sha256.Size*2 {
		return fmt.Errorf("update: 更新包 sha256 %q 非法: %w", info.SHA256, ErrInvalidFeed)
	}
	launch := c.Launch
	if launch == nil {
		return fmt.Errorf("update: 未注入更新安装器启动器")
	}
	report := func(p ApplyProgress) {
		if onProgress != nil {
			onProgress(p)
		}
		if bus != nil {
			bus.Publish(event.TopicUpdateProgress, event.UpdateProgress{
				Version: info.Version, Stage: p.Stage, Done: p.Done, Total: p.Total, SpeedBPS: p.SpeedBPS,
			})
		}
	}

	dir := filepath.Join(cacheDir, "update")
	name := fileNameFromURL(info.URL)
	if name == "" {
		name = "kusa-" + info.Version + ".zip"
	}
	dest := filepath.Join(dir, name)
	task := net.Task{
		URL: info.URL, Sources: []string{info.URL}, Dest: dest,
		OnProgress: func(p net.Progress) {
			report(ApplyProgress{Stage: event.UpdateStageDownloading, Done: p.BytesDone, Total: p.BytesTotal, SpeedBPS: float64(p.Speed)})
		},
	}
	report(ApplyProgress{Stage: event.UpdateStageDownloading})
	if err := d.Download(ctx, task); err != nil {
		return fmt.Errorf("update: 下载更新包失败: %w", err)
	}
	report(ApplyProgress{Stage: event.UpdateStageVerifying})
	if err := verifyFileSHA256(dest, info.SHA256); err != nil {
		_ = os.Remove(dest)
		_ = os.Remove(dest + ".part")
		return fmt.Errorf("update: 更新包 %s 校验失败: %w", name, err)
	}
	report(ApplyProgress{Stage: event.UpdateStageInstalling})
	if err := launch(ctx, dest); err != nil {
		return fmt.Errorf("update: 启动更新安装器失败: %w", err)
	}
	return nil
}

// verifyFileSHA256 校验文件摘要，不匹配返回 net.ErrChecksumMismatch。
func verifyFileSHA256(path, want string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("%w: 期望 %s，实际 %s", net.ErrChecksumMismatch, want, got)
	}
	return nil
}

// fileNameFromURL 取 URL 路径最后一段作为更新包文件名；空或含路径分隔符时返回空。
func fileNameFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	name := filepath.Base(u.Path)
	if name == "." || name == "/" || name == "" || strings.ContainsAny(name, "\\/") {
		return ""
	}
	return name
}

func validHTTPURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("需要带主机的 http/https URL")
	}
	return nil
}

// isNewer 判断 candidate 是否比 current 新：按 SemVer 2.0 优先级比较（含预发布标识），
// 任一方不是合法 SemVer 时回退到点分数字段比较。
func isNewer(candidate, current string) bool {
	a, b := semverWithV(candidate), semverWithV(current)
	if semver.IsValid(a) && semver.IsValid(b) {
		return semver.Compare(a, b) > 0
	}
	return compareNumericVersions(candidate, current)
}

// semverWithV 规范化版本串为带 v 前缀的 SemVer 文本；非法时返回空。
func semverWithV(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return ""
	}
	if v[0] != 'v' && v[0] != 'V' {
		v = "v" + v
	} else if v[0] == 'V' {
		v = "v" + v[1:]
	}
	if !semver.IsValid(v) {
		return ""
	}
	return v
}

// compareNumericVersions 提取点分数字段逐段比较，数字相同不代表更新。
func compareNumericVersions(candidate, current string) bool {
	a := parseVersion(candidate)
	b := parseVersion(current)
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// parseVersion 提取版本串的数字段，非数字段按 0 处理。
func parseVersion(v string) []int {
	v = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(v), "v"), "V")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			n = 0
		}
		out = append(out, n)
	}
	return out
}
