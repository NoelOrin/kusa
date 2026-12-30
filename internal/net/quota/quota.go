// Package quota 协调所有下载任务共享的连接配额、每主机限额、带宽节流与速度统计。
//
// 全局连接数与每主机连接数独立受限，
// 带宽使用令牌桶节流，速度按滑动窗口统计。
package quota

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"sync/atomic"
	"time"
)

const (
	throttleBurstBytes = 128 * 1024
	speedWindow        = 250 * time.Millisecond
)

// ReleaseFunc 归还一次连接配额；可重复调用，只有首次生效。
type ReleaseFunc func()

// Limiter 管理下载连接的配额与带宽。
type Limiter struct {
	maxConns   int
	perHost    int
	speedBytes int // 每秒字节数；<= 0 表示不限速

	global chan struct{}
	mu     sync.Mutex
	hosts  map[string]*hostQuota

	throttleMu sync.Mutex
	tokens     float64
	last       time.Time

	speedMu       sync.Mutex
	speedBytesSum atomic.Int64
	speed         atomic.Int64
	speedSnapshot time.Time
}

type hostQuota struct {
	sem  chan struct{}
	refs int
}

// NewLimiter 构造配额限制器。maxConns 与 perHost 小于 1 时按 1 处理；speedLimitKBps <= 0 表示不限速。
func NewLimiter(maxConns, perHost int, speedLimitKBps int) *Limiter {
	if maxConns < 1 {
		maxConns = 1
	}
	if perHost < 1 {
		perHost = 1
	}
	return &Limiter{
		maxConns:      maxConns,
		perHost:       perHost,
		speedBytes:    speedLimitKBps * 1024,
		global:        make(chan struct{}, maxConns),
		hosts:         make(map[string]*hostQuota),
		tokens:        throttleBurstBytes,
		last:          time.Now(),
		speedSnapshot: time.Now(),
	}
}

// MaxConnections 返回全局最大连接数。
func (l *Limiter) MaxConnections() int {
	return l.maxConns
}

// SpeedLimitKBps 返回限速值（KB/s）；<= 0 表示不限速。
func (l *Limiter) SpeedLimitKBps() int {
	return l.speedBytes / 1024
}

// ActiveConnections 返回当前占用的全局连接数。
func (l *Limiter) ActiveConnections() int {
	return len(l.global)
}

// Acquire 获取一次连接配额，先按主机后按全局顺序申请；任一失败都不占用配额。
func (l *Limiter) Acquire(ctx context.Context, host string) (ReleaseFunc, error) {
	if host == "" {
		return nil, fmt.Errorf("quota: 主机名不能为空")
	}
	entry := l.acquireHostEntry(host)
	if err := acquireSlot(ctx, entry.sem); err != nil {
		l.releaseHostEntry(host, entry)
		return nil, fmt.Errorf("quota: 申请 %s 连接失败: %w", host, err)
	}
	if err := acquireSlot(ctx, l.global); err != nil {
		releaseSlot(entry.sem)
		l.releaseHostEntry(host, entry)
		return nil, fmt.Errorf("quota: 申请全局连接失败: %w", err)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			releaseSlot(l.global)
			releaseSlot(entry.sem)
			l.releaseHostEntry(host, entry)
		})
	}, nil
}

// Throttle 按限速额度等待 bytes 字节可用；上下文取消时归还已预留额度。
func (l *Limiter) Throttle(ctx context.Context, bytes int) error {
	if bytes <= 0 || l.speedBytes <= 0 {
		return nil
	}
	rate := float64(l.speedBytes)
	delay := l.reserve(bytes, rate)
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		l.refund(bytes, rate)
		return fmt.Errorf("quota: 带宽节流中断: %w", ctx.Err())
	}
}

// Record 记录已下载字节，供 Speed 滑动窗口统计。
func (l *Limiter) Record(bytes int64) {
	if bytes > 0 {
		l.speedBytesSum.Add(bytes)
	}
}

// Speed 返回最近的下载速度（字节/秒）。
func (l *Limiter) Speed() int64 {
	l.speedMu.Lock()
	defer l.speedMu.Unlock()
	now := time.Now()
	elapsed := now.Sub(l.speedSnapshot)
	if elapsed >= speedWindow {
		bytes := l.speedBytesSum.Swap(0)
		l.speed.Store(int64(float64(bytes) / elapsed.Seconds()))
		l.speedSnapshot = now
	}
	return l.speed.Load()
}

func (l *Limiter) acquireHostEntry(host string) *hostQuota {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry := l.hosts[host]
	if entry == nil {
		entry = &hostQuota{sem: make(chan struct{}, l.perHost)}
		l.hosts[host] = entry
	}
	entry.refs++
	return entry
}

func (l *Limiter) releaseHostEntry(host string, entry *hostQuota) {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry.refs--
	if entry.refs == 0 && l.hosts[host] == entry {
		delete(l.hosts, host)
	}
}

func acquireSlot(ctx context.Context, sem chan struct{}) error {
	select {
	case sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func releaseSlot(sem chan struct{}) {
	<-sem
}

func (l *Limiter) reserve(bytes int, rate float64) time.Duration {
	l.throttleMu.Lock()
	defer l.throttleMu.Unlock()
	now := time.Now()
	l.tokens = min(throttleBurstBytes, l.tokens+now.Sub(l.last).Seconds()*rate)
	l.last = now
	l.tokens -= float64(bytes)
	if l.tokens >= 0 {
		return 0
	}
	delay := time.Duration(-l.tokens / rate * float64(time.Second))
	// 将负债推迟到未来，使后续并发请求在同一时间轴上排队。
	l.tokens = 0
	l.last = now.Add(delay)
	return delay
}

func (l *Limiter) refund(bytes int, rate float64) {
	l.throttleMu.Lock()
	defer l.throttleMu.Unlock()
	now := time.Now()
	l.tokens = min(throttleBurstBytes, l.tokens+float64(bytes))
	if l.tokens >= 0 {
		l.last = now
		return
	}
	l.last = now.Add(time.Duration(-l.tokens / rate * float64(time.Second)))
}

// HostOfURL 提取 URL 的主机名，供 Acquire 使用；解析失败时返回空串。
func HostOfURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}
