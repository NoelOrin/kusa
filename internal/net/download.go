// Package net 负责从多个镜像源下载并校验文件。
//
// Minecraft 的下载必须支持镜像：官方源在国内不可达是常态。
// 策略是「按优先顺序重试」而不是负载均衡——主源可用时不该打到备用源。
// 下载过程经 sources 排序、quota 配额与限速、rangedl 自适应分段、queue 进度聚合，
// 进度快照由 Task.OnProgress 串行发出；事件发布由 app 层负责。
package net

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/NoelOrin/kusa/internal/log"
	"github.com/NoelOrin/kusa/internal/net/queue"
	"github.com/NoelOrin/kusa/internal/net/quota"
	"github.com/NoelOrin/kusa/internal/net/rangedl"
	"github.com/NoelOrin/kusa/internal/net/sources"
)

// ErrChecksumMismatch 表示下载内容的 sha1 与期望不符。
var ErrChecksumMismatch = errors.New("net: 校验和不匹配")

// ErrLengthMismatch 表示下载内容的长度与期望不符。
var ErrLengthMismatch = errors.New("net: 长度不匹配")

var (
	// readIdleTimeout 是单次读取允许的最长无进展时间，超过即视为连接卡住。
	readIdleTimeout = 15 * time.Second
	// reconnectDelay 是同一来源两次尝试之间的等待。
	reconnectDelay = 200 * time.Millisecond
)

// maxSourceAttempts 是同一来源的最大尝试次数，达到上限后换源，避免无限重试。
const maxSourceAttempts = 3

// defaultLimiter 是所有未显式指定 Limiter 的下载器共享的全局配额与速度统计。
var defaultLimiter = quota.NewLimiter(64, 64, 0)

// Task 是一个待下载文件。
type Task struct {
	// URL 是主地址。
	URL string
	// Mirrors 是备用地址，按顺序尝试。
	Mirrors []string
	// Sources 是完整候选地址，非空时取代 URL 与 Mirrors 并按给定顺序尝试。
	Sources []string
	// Dest 是落盘路径，目录会自动创建。
	Dest string
	// SHA1 是期望的十六进制校验和；空表示不校验。
	SHA1 string
	// Size 是期望字节数；0 表示未知，不做长度校验。
	Size int64
	// OnProgress 是可选的进度回调，由产生方串行调用。
	OnProgress func(Progress)
}

// Downloader 执行下载任务。
type Downloader struct {
	// Client 是 HTTP 客户端；零值使用带超时的默认客户端。
	Client *http.Client
	// Concurrency 控制同时下载数。
	Concurrency int
	// PreferMojang 为 true 时优先使用官方源，否则优先 BMCLAPI/MirrorZ。
	PreferMojang bool
	// Limiter 是全局连接配额与限速器；零值使用共享的默认限制器。
	Limiter *quota.Limiter
	// Log 是可选的结构化日志器。
	Log *slog.Logger
	// VerifyCachePath 是校验缓存文件路径；为空时只在进程内缓存，不落盘。
	VerifyCachePath string

	managerOnce sync.Once
	manager     *queue.Manager
	verifyOnce  sync.Once
	verify      *verifyCache
}

// New 构造一个下载器。
func New(concurrency int) *Downloader {
	if concurrency < 1 {
		concurrency = 1
	}
	return &Downloader{
		Client:      &http.Client{Timeout: 5 * time.Minute},
		Concurrency: concurrency,
		Limiter:     defaultLimiter,
	}
}

// Cancel 取消当前下载器正在执行的下载任务。
func (d *Downloader) Cancel() {
	d.initManager()
	d.manager.Cancel()
}

// Speed 返回当前全局下载速度（字节/秒）。
func (d *Downloader) Speed() int64 {
	return d.limiter().Speed()
}

// ActiveConnections 返回当前全局活跃连接数。
func (d *Downloader) ActiveConnections() int {
	return d.limiter().ActiveConnections()
}

// Download 下载单个任务。已存在且校验通过的文件直接跳过。
func (d *Downloader) Download(ctx context.Context, task Task) error {
	if task.Dest == "" {
		return fmt.Errorf("net: 下载任务缺少目标路径")
	}
	lim := d.limiter()
	emitter := newProgressEmitter(task.OnProgress)
	emitQueue := func(p queue.Progress) {
		emitter.Emit(Progress{
			Done:              p.Done,
			Total:             p.Total,
			BytesDone:         p.BytesDone,
			BytesTotal:        p.BytesTotal,
			Speed:             lim.Speed(),
			ActiveConnections: lim.ActiveConnections(),
		})
	}

	if ok, err := d.verifyFile(task); ok {
		size := task.Size
		if size <= 0 {
			if info, statErr := os.Stat(task.Dest); statErr == nil {
				size = info.Size()
			}
		}
		emitQueue(queue.Progress{Done: 1, Total: 1, BytesDone: size, BytesTotal: size})
		return nil
	} else if err != nil {
		return err
	}

	urls := candidateURLs(task, d.PreferMojang)
	if len(urls) == 0 {
		return fmt.Errorf("net: %s 没有可用地址", task.Dest)
	}

	d.initManager()
	if err := d.manager.Run(ctx, []queue.Task{{
		Dest: task.Dest,
		Size: task.Size,
		Execute: func(runCtx context.Context, report func(int64)) error {
			return d.fetchAll(runCtx, urls, task, lim, report)
		},
	}}, emitQueue); err != nil {
		return err
	}
	d.rememberVerified(task)
	return nil
}

// candidateURLs 生成去重后的候选地址列表；显式 Sources 不重排。
func candidateURLs(task Task, preferMojang bool) []string {
	var raw []string
	if len(task.Sources) > 0 {
		raw = task.Sources
	} else {
		for _, u := range append([]string{task.URL}, task.Mirrors...) {
			if u == "" {
				continue
			}
			raw = append(raw, sources.For(sources.KindAuto, u, preferMojang)...)
		}
		raw = sources.Order(raw, preferMojang)
	}
	seen := make(map[string]bool, len(raw))
	var urls []string
	for _, u := range raw {
		u = strings.TrimSpace(u)
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		urls = append(urls, u)
	}
	return urls
}

// fetchAll 按序尝试每个候选源；同一来源遇到可续传错误时重连并保留 .part。
// 校验或长度失败视为内容无效，丢弃 .part 后重下；全部来源失败时返回末次错误。
func (d *Downloader) fetchAll(ctx context.Context, urls []string, task Task, lim *quota.Limiter, report func(int64)) error {
	if err := os.MkdirAll(filepath.Dir(task.Dest), 0o755); err != nil {
		return fmt.Errorf("net: 创建目录失败: %w", err)
	}
	tmp := task.Dest + ".part"

	var lastErr error
	logger := log.OrDiscard(d.Log)
	for _, u := range urls {
		for attempt := 0; attempt < maxSourceAttempts; attempt++ {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("net: 下载已取消: %w", err)
			}
			err := d.fetch(ctx, u, tmp, task, lim, report)
			if err == nil {
				return nil
			}
			if ctx.Err() != nil {
				return fmt.Errorf("net: 下载已取消: %w", ctx.Err())
			}
			lastErr = err
			logger.Debug("下载源尝试失败", log.KeyDest, task.Dest, log.KeySource, u, "attempt", attempt+1, log.KeyErr, err)
			if errors.Is(err, ErrChecksumMismatch) || errors.Is(err, ErrLengthMismatch) {
				// 内容校验失败不能续传，丢弃后从头重下。
				_ = os.Remove(tmp)
				_ = os.Remove(tmp + ".state")
			}
			if attempt+1 < maxSourceAttempts && reconnectDelay > 0 {
				timer := time.NewTimer(reconnectDelay)
				select {
				case <-timer.C:
				case <-ctx.Done():
					timer.Stop()
					return fmt.Errorf("net: 下载已取消: %w", ctx.Err())
				}
			}
		}
	}
	if lastErr == nil {
		return fmt.Errorf("net: %s 没有可用地址", task.Dest)
	}
	logger.Warn("下载全部地址失败", log.KeyDest, task.Dest, "urls", len(urls), log.KeyErr, lastErr)
	return fmt.Errorf("net: 下载 %s 全部地址失败: %w", task.Dest, lastErr)
}

// fetch 从单个地址下载到 .part 并原子改名。
func (d *Downloader) fetch(ctx context.Context, url, tmp string, task Task, lim *quota.Limiter, report func(int64)) error {
	if task.Size == 0 || task.Size >= rangedl.SmallFileThreshold {
		ok, err := rangedl.Try(ctx, url, tmp, task.Size, lim, report)
		if err != nil {
			return err
		}
		if ok {
			return finalizeDownload(tmp, task)
		}
		// 当前源不支持 Range，或文件低于分段阈值：清理分段临时状态后顺序下载。
		_ = os.Remove(tmp)
		_ = os.Remove(tmp + ".state")
	}
	return d.fetchSequential(ctx, url, tmp, task, lim, report)
}

// fetchSequential 使用单连接顺序下载，用于小文件或不支持 Range 的源。
// 已有 .part 时通过 Range 从文件末尾续传；服务器忽略 Range 时从头重下。
func (d *Downloader) fetchSequential(ctx context.Context, url, tmp string, task Task, lim *quota.Limiter, report func(int64)) error {
	stateFile := tmp + ".state"
	if _, err := os.Stat(stateFile); err == nil {
		// 分段下载留下的预分配文件无法按文件长度判断进度，顺序下载从头开始。
		_ = os.Remove(tmp)
		_ = os.Remove(stateFile)
	}
	var existing int64
	if info, err := os.Stat(tmp); err == nil {
		if info.IsDir() {
			return fmt.Errorf("net: 临时路径 %s 是目录", tmp)
		}
		existing = info.Size()
		if task.Size > 0 && existing > task.Size {
			_ = os.Remove(tmp)
			existing = 0
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("net: 检查临时文件失败: %w", err)
	}
	if task.Size > 0 && existing == task.Size {
		return finalizeDownload(tmp, task)
	}

	release, err := lim.Acquire(ctx, quota.HostOfURL(url))
	if err != nil {
		return err
	}
	defer release()

	reqCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var idle atomic.Bool
	timer := time.AfterFunc(readIdleTimeout, func() {
		idle.Store(true)
		cancel()
	})
	defer timer.Stop()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("构造请求失败: %w", err)
	}
	if existing > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", existing))
	}
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := d.client().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if idle.Load() {
			return fmt.Errorf("net: 请求 %s 超时: %w", url, context.DeadlineExceeded)
		}
		return fmt.Errorf("请求 %s 失败: %w", url, err)
	}
	defer resp.Body.Close()
	timer.Reset(readIdleTimeout)

	switch {
	case resp.StatusCode == http.StatusPartialContent && existing > 0:
		start, _, total, ok := parseContentRangeHeader(resp.Header.Get("Content-Range"))
		if !ok || start != existing || (task.Size > 0 && total > 0 && total != task.Size) {
			_ = os.Remove(tmp)
			return fmt.Errorf("net: %s 的 Range 响应与本地进度不一致", url)
		}
	case resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && existing > 0:
		_ = os.Remove(tmp)
		return fmt.Errorf("net: %s 拒绝续传 Range", url)
	case resp.StatusCode == http.StatusOK:
		// 服务器忽略 Range（或本地没有进度），从头写入。
		existing = 0
	default:
		return fmt.Errorf("请求 %s 返回 %s", url, resp.Status)
	}
	if existing == 0 && task.Size > 0 && resp.ContentLength >= 0 && resp.ContentLength != task.Size {
		return fmt.Errorf("%w: 期望 %d 字节，响应声明 %d", ErrLengthMismatch, task.Size, resp.ContentLength)
	}

	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if existing > 0 {
		flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
	}
	f, err := os.OpenFile(tmp, flags, 0o644)
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	buf := make([]byte, 64*1024)
	written := existing
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			timer.Reset(readIdleTimeout)
			if err := lim.Throttle(ctx, n); err != nil {
				f.Close()
				return err
			}
			if _, err := f.Write(buf[:n]); err != nil {
				f.Close()
				return fmt.Errorf("写入失败: %w", err)
			}
			lim.Record(int64(n))
			written += int64(n)
			report(int64(n))
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			f.Close()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if idle.Load() {
				return fmt.Errorf("net: 读取 %s 超时: %w", url, context.DeadlineExceeded)
			}
			return fmt.Errorf("读取失败: %w", readErr)
		}
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("关闭文件失败: %w", err)
	}
	if task.Size > 0 && written != task.Size {
		_ = os.Remove(tmp)
		return fmt.Errorf("%w: 期望 %d 字节，实际 %d", ErrLengthMismatch, task.Size, written)
	}
	return finalizeDownload(tmp, task)
}

// parseContentRangeHeader 解析 bytes from-to/total，total 为 * 时返回 -1。
func parseContentRangeHeader(header string) (start, end, total int64, ok bool) {
	header = strings.TrimSpace(header)
	if !strings.HasPrefix(header, "bytes ") {
		return 0, 0, 0, false
	}
	parts := strings.SplitN(strings.TrimPrefix(header, "bytes "), "/", 2)
	if len(parts) != 2 {
		return 0, 0, 0, false
	}
	bounds := strings.SplitN(parts[0], "-", 2)
	if len(bounds) != 2 {
		return 0, 0, 0, false
	}
	s, err1 := strconv.ParseInt(bounds[0], 10, 64)
	e, err2 := strconv.ParseInt(bounds[1], 10, 64)
	if err1 != nil || err2 != nil || s < 0 || e < s {
		return 0, 0, 0, false
	}
	total = -1
	if parts[1] != "*" {
		t, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || t <= 0 {
			return 0, 0, 0, false
		}
		total = t
	}
	return s, e, total, true
}

// finalizeDownload 校验分段下载结果并原子落盘。
func finalizeDownload(tmp string, task Task) error {
	if task.Size > 0 {
		info, err := os.Stat(tmp)
		if err != nil {
			return fmt.Errorf("net: 检查临时文件失败: %w", err)
		}
		if info.Size() != task.Size {
			return fmt.Errorf("%w: 期望 %d 字节，实际 %d", ErrLengthMismatch, task.Size, info.Size())
		}
	}
	if task.SHA1 != "" {
		sum, err := sha1File(tmp)
		if err != nil {
			return err
		}
		if !equalFold(sum, task.SHA1) {
			return fmt.Errorf("%w: 期望 %s，实际 %s", ErrChecksumMismatch, task.SHA1, sum)
		}
	}
	return promote(tmp, task.Dest)
}

func promote(tmp, dest string) error {
	if err := os.Remove(dest); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("net: 清理旧文件失败: %w", err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		return fmt.Errorf("net: 重命名失败: %w", err)
	}
	_ = os.Remove(tmp + ".state")
	return nil
}

func (d *Downloader) limiter() *quota.Limiter {
	if d.Limiter != nil {
		return d.Limiter
	}
	return defaultLimiter
}

func (d *Downloader) initManager() {
	d.managerOnce.Do(func() {
		d.manager = queue.NewManager(d.Concurrency)
	})
}

func (d *Downloader) client() *http.Client {
	if d.Client != nil {
		return d.Client
	}
	return &http.Client{Timeout: 5 * time.Minute}
}

// verifyFile 判断已有文件是否满足任务要求。
//
// 返回 (false, nil) 表示需要下载；返回 error 表示连判断都做不到。
// 文件大小与修改时间未变且通过过 SHA1 校验时直接复用缓存结果，避免每次启动重读整份文件。
func (d *Downloader) verifyFile(task Task) (bool, error) {
	info, err := os.Stat(task.Dest)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("net: 检查 %s 失败: %w", task.Dest, err)
	}
	if info.IsDir() {
		return false, fmt.Errorf("net: %s 是目录", task.Dest)
	}
	if task.Size > 0 && info.Size() != task.Size {
		return false, nil
	}
	if task.SHA1 == "" {
		return true, nil
	}
	cache := d.verifyState()
	size, mtime := info.Size(), info.ModTime().UnixNano()
	if cache.lookup(task.Dest, size, mtime, task.SHA1) {
		return true, nil
	}

	sum, err := sha1File(task.Dest)
	if err != nil {
		return false, err
	}
	if !equalFold(sum, task.SHA1) {
		cache.forget(task.Dest)
		return false, nil
	}
	cache.record(task.Dest, size, mtime, sum)
	return true, nil
}

func sha1File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("net: 打开 %s 失败: %w", path, err)
	}
	defer f.Close()

	h := sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("net: 读取 %s 失败: %w", path, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// equalFold 比较十六进制串，忽略大小写。
func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if x >= 'A' && x <= 'F' {
			x += 'a' - 'A'
		}
		if y >= 'A' && y <= 'F' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}
