// Package rangedl 提供 HTTP Range 探测、自适应分段并发下载与回退信号。
//
// 自适应分段下载：小文件直接跳过探测；分段速度明显偏低时
// 拆分并重试；服务器不支持 Range 时返回 (false, nil)，由调用方回退顺序下载。
package rangedl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/NoelOrin/kusa/internal/net/quota"
)

// SmallFileThreshold 是跳过 Range 探测的大小阈值。
const SmallFileThreshold = 4 * 1024 * 1024

const (
	targetSegmentSize       = 8 * 1024 * 1024
	maxSegmentCount         = 1024
	maxExpandedSegmentCount = maxSegmentCount * 2
	bufferSize              = 64 * 1024
	perFileConnectionLimit  = 8
	maxSegmentRetries       = 2
)

var (
	readTimeout                      = 15 * time.Second
	slowCheck                        = 8 * time.Second
	retryDelay                       = 250 * time.Millisecond
	slowSpeedBytesPerSecond          = int64(50 * 1024)
	clearlyFastSegmentBytesPerSecond = int64(128 * 1024)
	slowSplitThreshold               = int64(2 * 1024 * 1024)
	minRestartRemaining              = int64(1 * 1024 * 1024)
)

var errRangeNotSupported = errors.New("rangedl: 服务器不支持可靠的 Range")

type slowSegmentError struct{ message string }

func (e *slowSegmentError) Error() string { return e.message }

type segment struct {
	id             int
	start, end     int64
	downloaded     int64
	failures       int
	lastRateSample time.Time
}

func (s *segment) remaining() int64 { return s.end - s.start - s.downloaded + 1 }
func (s *segment) offset() int64    { return s.start + s.downloaded }

type rateSample struct {
	bytesPerSecond float64
	updatedAt      time.Time
}

// segmentState 是单个分段已写入的字节数，用于跨尝试/跨进程续传。
type segmentState struct {
	ID         int   `json:"id"`
	Start      int64 `json:"start"`
	End        int64 `json:"end"`
	Downloaded int64 `json:"downloaded"`
}

type downloadState struct {
	Size     int64          `json:"size"`
	Segments []segmentState `json:"segments"`
}

func statePath(partPath string) string { return partPath + ".state" }

// validSegments 校验分段状态恰好无缝覆盖 [0, size)，且进度不越界。
func validSegments(segs []segmentState, size int64) bool {
	if len(segs) == 0 || len(segs) > maxExpandedSegmentCount {
		return false
	}
	sort.Slice(segs, func(i, j int) bool { return segs[i].Start < segs[j].Start })
	ids := make(map[int]bool, len(segs))
	var expected int64
	for _, seg := range segs {
		if seg.ID <= 0 || ids[seg.ID] {
			return false
		}
		ids[seg.ID] = true
		if seg.Start != expected || seg.End < seg.Start || seg.End >= size {
			return false
		}
		length := seg.End - seg.Start + 1
		if seg.Downloaded < 0 || seg.Downloaded > length {
			return false
		}
		expected = seg.End + 1
	}
	return expected == size
}

func loadState(partPath string, size int64) ([]segmentState, bool) {
	data, err := os.ReadFile(statePath(partPath))
	if err != nil {
		return nil, false
	}
	var st downloadState
	if err := json.Unmarshal(data, &st); err != nil || st.Size != size {
		return nil, false
	}
	if !validSegments(st.Segments, size) {
		return nil, false
	}
	return st.Segments, true
}

func preparePart(partPath string, size int64) error {
	_ = os.Remove(statePath(partPath))
	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("rangedl: 创建临时文件失败: %w", err)
	}
	if err := f.Truncate(size); err != nil {
		f.Close()
		return fmt.Errorf("rangedl: 预分配临时文件失败: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("rangedl: 关闭临时文件失败: %w", err)
	}
	return nil
}

// Try 尝试以分段并发方式将 url 下载到 partPath。
//
// size < 0 表示长度未知，会先发 Range: bytes=0-0 探测。返回 (false, nil) 表示
// 当前源不支持 Range（或文件过小），调用方应回退顺序下载；返回 (false, err) 表示
// 真实下载错误。成功时返回 (true, nil)。失败或取消时保留 partPath 与进度状态，
// 供下一次调用按 Range 续传；调用方校验通过后自行落盘并清理。
// lim 不可为 nil；onBytes 由本函数串行调用。
func Try(ctx context.Context, url, partPath string, size int64, lim *quota.Limiter, onBytes func(int64)) (ok bool, err error) {
	if size >= 0 && size < SmallFileThreshold {
		return false, nil
	}
	host := quota.HostOfURL(url)
	if size < 0 {
		probed, supported := probe(ctx, url, host, lim)
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if !supported || probed < SmallFileThreshold {
			return false, nil
		}
		size = probed
	}
	saved, hasSaved := loadState(partPath, size)
	if hasSaved {
		if info, statErr := os.Stat(partPath); statErr != nil || info.Size() != size {
			hasSaved = false
			saved = nil
		}
	}
	if !hasSaved {
		if err := preparePart(partPath, size); err != nil {
			return false, err
		}
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	s := &session{
		url:      url,
		partPath: partPath,
		size:     size,
		host:     host,
		lim:      lim,
		onBytes:  onBytes,
		segments: make(chan segment, maxExpandedSegmentCount),
		state:    make(map[int]segmentState),
		ctx:      runCtx,
		cancel:   cancel,
	}
	initialCount := s.enqueueInitial(size, saved)

	workerCount := min(initialCount, min(perFileConnectionLimit, lim.MaxConnections()))
	var wg sync.WaitGroup
	for range workerCount {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.runWorker()
		}()
	}
	wg.Wait()

	if s.rangeNotSupported.Load() {
		_ = os.Remove(partPath)
		_ = os.Remove(statePath(partPath))
		return false, nil
	}
	if ctx.Err() != nil {
		_ = s.saveState()
		return false, ctx.Err()
	}
	if failErr := s.failure(); failErr != nil {
		_ = s.saveState()
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		return false, fmt.Errorf("rangedl: 分段下载失败: %w", failErr)
	}
	if got := s.downloaded.Load(); got != size {
		_ = s.saveState()
		return false, fmt.Errorf("rangedl: 分段下载不完整：已写入 %d，应为 %d", got, size)
	}
	_ = os.Remove(statePath(partPath))
	return true, nil
}

func probe(ctx context.Context, url, host string, lim *quota.Limiter) (int64, bool) {
	probeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	release, err := lim.Acquire(ctx, host)
	if err != nil {
		return 0, false
	}
	defer release()

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, url, nil)
	if err != nil {
		return 0, false
	}
	req.Header.Set("Range", "bytes=0-0")
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		return 0, false
	}
	return parseContentRange(resp.Header.Get("Content-Range"), 0, 0)
}

// parseContentRange 校验 bytes from-to/total 与期望分段一致，返回 total。
func parseContentRange(header string, from, to int64) (int64, bool) {
	header = strings.TrimSpace(header)
	if !strings.HasPrefix(header, "bytes ") {
		return 0, false
	}
	parts := strings.SplitN(strings.TrimPrefix(header, "bytes "), "/", 2)
	if len(parts) != 2 {
		return 0, false
	}
	bounds := strings.SplitN(parts[0], "-", 2)
	if len(bounds) != 2 {
		return 0, false
	}
	gotFrom, err1 := strconv.ParseInt(bounds[0], 10, 64)
	gotTo, err2 := strconv.ParseInt(bounds[1], 10, 64)
	total, err3 := strconv.ParseInt(parts[1], 10, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, false
	}
	if gotFrom != from || gotTo != to || total <= 0 || parts[1] == "*" {
		return total, false
	}
	return total, true
}

type session struct {
	url, partPath, host string
	size                int64
	lim                 *quota.Limiter
	onBytes             func(int64)
	segments            chan segment
	ctx                 context.Context
	cancel              context.CancelFunc

	downloaded  atomic.Int64
	nextID      atomic.Int64
	outstanding atomic.Int64

	rates          sync.Map
	completedMu    sync.Mutex
	completedRates []float64
	bytesMu        sync.Mutex
	stateMu        sync.Mutex
	state          map[int]segmentState
	saveMu         sync.Mutex

	failOnce          sync.Once
	failureErr        error
	rangeNotSupported atomic.Bool
}

// enqueueInitial 恢复已有分段状态或生成初始分段，返回仍需下载的分段数。
func (s *session) enqueueInitial(total int64, saved []segmentState) int {
	if len(saved) == 0 {
		count := int(min(maxSegmentCount, max(1, (total-1)/targetSegmentSize+1)))
		segmentSize := (total + int64(count) - 1) / int64(count)
		id := 0
		for start := int64(0); start < total; start += segmentSize {
			end := min(total-1, start+segmentSize-1)
			id++
			saved = append(saved, segmentState{ID: id, Start: start, End: end})
		}
	}

	var active []segment
	var maxID, doneBytes int64
	s.stateMu.Lock()
	for _, st := range saved {
		s.state[st.ID] = st
		if int64(st.ID) > maxID {
			maxID = int64(st.ID)
		}
		doneBytes += st.Downloaded
		if st.Downloaded < st.End-st.Start+1 {
			active = append(active, segment{id: st.ID, start: st.Start, end: st.End, downloaded: st.Downloaded})
		}
	}
	s.stateMu.Unlock()

	s.nextID.Store(maxID)
	s.outstanding.Store(int64(len(active)))
	s.downloaded.Store(doneBytes)
	for _, seg := range active {
		s.segments <- seg
	}
	if len(active) == 0 {
		close(s.segments)
	}
	_ = s.saveState()
	return len(active)
}

// record 把分段当前进度写入内存状态，供持久化与续传。
func (s *session) record(seg *segment) {
	s.stateMu.Lock()
	s.state[seg.id] = segmentState{ID: seg.id, Start: seg.start, End: seg.end, Downloaded: seg.downloaded}
	s.stateMu.Unlock()
}

// saveState 原子写入分段进度状态；失败只影响跨进程续传，不中断当前下载。
func (s *session) saveState() error {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	s.stateMu.Lock()
	list := make([]segmentState, 0, len(s.state))
	for _, st := range s.state {
		list = append(list, st)
	}
	s.stateMu.Unlock()
	sort.Slice(list, func(i, j int) bool { return list[i].Start < list[j].Start })
	data, err := json.Marshal(downloadState{Size: s.size, Segments: list})
	if err != nil {
		return err
	}
	path := statePath(s.partPath)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *session) fail(err error) {
	s.failOnce.Do(func() { s.failureErr = err })
}

func (s *session) failure() error {
	return s.failureErr
}

func (s *session) runWorker() {
	for {
		select {
		case <-s.ctx.Done():
			return
		case seg, ok := <-s.segments:
			if !ok {
				return
			}
			err := s.downloadSegment(&seg)
			if err == nil {
				_ = s.saveState()
				if s.outstanding.Add(-1) == 0 {
					close(s.segments)
				}
				continue
			}
			if errors.Is(err, errRangeNotSupported) {
				s.rangeNotSupported.Store(true)
				s.cancel()
				return
			}
			if s.ctx.Err() != nil {
				return
			}
			if s.recover(&seg) {
				continue
			}
			s.fail(err)
			s.cancel()
			return
		}
	}
}

func (s *session) recover(seg *segment) bool {
	if seg.failures >= maxSegmentRetries || seg.remaining() <= 0 {
		return false
	}
	seg.failures++
	if seg.remaining() >= slowSplitThreshold && s.nextID.Load() < maxExpandedSegmentCount {
		splitStart := seg.offset() + seg.remaining()/2
		split := segment{id: int(s.nextID.Add(1)), start: splitStart, end: seg.end}
		seg.end = splitStart - 1
		s.outstanding.Add(1)
		s.record(seg)
		s.record(&split)
		s.segments <- *seg
		s.segments <- split
	} else {
		s.record(seg)
		s.segments <- *seg
	}
	if retryDelay > 0 {
		timer := time.NewTimer(retryDelay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-s.ctx.Done():
			return false
		}
	}
	return true
}

func (s *session) downloadSegment(seg *segment) error {
	release, err := s.lim.Acquire(s.ctx, s.host)
	if err != nil {
		return err
	}
	defer release()
	defer s.rates.Delete(seg.id)

	f, err := os.OpenFile(s.partPath, os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("rangedl: 打开临时文件失败: %w", err)
	}
	defer f.Close()

	reqCtx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	var idle atomic.Bool
	timer := time.AfterFunc(readTimeout, func() {
		idle.Store(true)
		cancel()
	})
	defer timer.Stop()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, s.url, nil)
	if err != nil {
		return fmt.Errorf("rangedl: 构造分段请求失败: %w", err)
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", seg.offset(), seg.end))
	req.Header.Set("Accept-Encoding", "identity")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if s.ctx.Err() == nil && idle.Load() {
			return &slowSegmentError{"rangedl: 分段请求超时"}
		}
		return fmt.Errorf("rangedl: 分段请求失败: %w", err)
	}
	defer resp.Body.Close()
	timer.Reset(readTimeout)
	if resp.StatusCode >= 500 {
		return fmt.Errorf("rangedl: 服务器返回 %s", resp.Status)
	}
	if resp.StatusCode != http.StatusPartialContent {
		return errRangeNotSupported
	}
	if _, ok := parseContentRange(resp.Header.Get("Content-Range"), seg.offset(), seg.end); !ok {
		return errRangeNotSupported
	}

	started := time.Now()
	var attemptBytes int64
	buf := make([]byte, bufferSize)
	for seg.remaining() > 0 {
		n, readErr := resp.Body.Read(buf)
		if errors.Is(readErr, context.DeadlineExceeded) && s.ctx.Err() == nil {
			return &slowSegmentError{"rangedl: 分段读取超时"}
		}
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			if s.ctx.Err() == nil && idle.Load() {
				return &slowSegmentError{"rangedl: 分段读取超时"}
			}
			return fmt.Errorf("rangedl: 读取分段失败: %w", readErr)
		}
		if n == 0 {
			break
		}
		n = int(min(int64(n), seg.remaining()))
		if err := s.lim.Throttle(s.ctx, n); err != nil {
			return err
		}
		if _, err := f.WriteAt(buf[:n], seg.offset()); err != nil {
			return fmt.Errorf("rangedl: 写入临时文件失败: %w", err)
		}
		timer.Reset(readTimeout)
		s.lim.Record(int64(n))
		seg.downloaded += int64(n)
		attemptBytes += int64(n)
		s.downloaded.Add(int64(n))
		s.emitBytes(int64(n))
		s.record(seg)

		now := time.Now()
		if now.Sub(seg.lastRateSample) >= slowCheck/2 {
			seg.lastRateSample = now
			rate := float64(attemptBytes) / max(0.001, now.Sub(started).Seconds())
			s.rates.Store(seg.id, rateSample{bytesPerSecond: rate, updatedAt: now})
			if s.isSignificantlySlow(seg, attemptBytes, started, now) {
				return &slowSegmentError{"rangedl: 分段速度明显低于其他连接"}
			}
		}
	}
	if seg.remaining() > 0 {
		return fmt.Errorf("rangedl: 分段 %d 提前结束，还剩 %d 字节: %w", seg.id, seg.remaining(), io.ErrUnexpectedEOF)
	}
	s.addCompletedRate(float64(attemptBytes) / max(0.001, time.Since(started).Seconds()))
	return nil
}

func (s *session) isSignificantlySlow(seg *segment, attemptBytes int64, started, now time.Time) bool {
	if s.hasSpeedLimit() || seg.remaining() < minRestartRemaining {
		return false
	}
	elapsed := max(0.001, now.Sub(started).Seconds())
	ownRate := float64(attemptBytes) / elapsed

	var rates []float64
	s.rates.Range(func(key, value any) bool {
		sample := value.(rateSample)
		if key.(int) != seg.id && now.Sub(sample.updatedAt) <= 2*time.Second && sample.bytesPerSecond > 0 {
			rates = append(rates, sample.bytesPerSecond)
		}
		return true
	})
	if len(rates) == 0 {
		s.completedMu.Lock()
		rates = append([]float64(nil), s.completedRates...)
		s.completedMu.Unlock()
	}
	if len(rates) == 0 {
		return false
	}
	sort.Float64s(rates)
	median := rates[len(rates)/2]
	fastest := rates[len(rates)-1]
	hasClearlyFaster := fastest >= float64(clearlyFastSegmentBytesPerSecond) && ownRate*4 < fastest
	relativelySlow := median >= float64(clearlyFastSegmentBytesPerSecond) && ownRate*4 < median
	absolutelySlow := ownRate < float64(slowSpeedBytesPerSecond) && hasClearlyFaster
	return relativelySlow || absolutelySlow
}

func (s *session) hasSpeedLimit() bool {
	// 限速由 quota 内部统一执行；限速时暂停慢连接判定，避免所有连接一起重启。
	return s.lim.SpeedLimitKBps() > 0
}

func (s *session) addCompletedRate(rate float64) {
	s.completedMu.Lock()
	defer s.completedMu.Unlock()
	s.completedRates = append(s.completedRates, rate)
	if len(s.completedRates) > 8 {
		s.completedRates = s.completedRates[len(s.completedRates)-8:]
	}
}

func (s *session) emitBytes(n int64) {
	if s.onBytes == nil {
		return
	}
	s.bytesMu.Lock()
	defer s.bytesMu.Unlock()
	s.onBytes(n)
}
