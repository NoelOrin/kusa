package ui

import (
	"math"
	"reflect"
	"strings"
	"sync"

	"github.com/NoelOrin/kusa/internal/mc/memory"
)

// ProgressView 是下载或安装进度的只读快照。
type ProgressView struct {
	// Name 是任务名（文件名或版本 ID）。
	Name string
	// Step 是当前步骤或来源。
	Step string
	// Done 与 Total 是已完成量与总量。
	Done, Total int64
	// SpeedBPS 是字节每秒速度，仅下载有值。
	SpeedBPS float64
}

// MemoryInfoView 是系统物理内存快照（字节）。
type MemoryInfoView struct {
	TotalBytes     uint64
	AvailableBytes uint64
}

// Merge 用更新的进度快照覆盖指标，并保留已有的名称与步骤。
func (p *ProgressView) Merge(next ProgressView) {
	if next.Name != "" {
		p.Name = next.Name
	}
	if next.Step != "" {
		p.Step = next.Step
	}
	p.Done = next.Done
	p.Total = next.Total
	p.SpeedBPS = next.SpeedBPS
}

// Percent 返回 0 到 1 之间的完成比例；总量未知时为 0。
func (p ProgressView) Percent() float32 {
	if p.Total <= 0 {
		return 0
	}
	v := float32(p.Done) / float32(p.Total)
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// InstanceView 是实例列表的只读快照。
type InstanceView struct {
	// Name 是实例名。
	Name string
	// VersionID 是游戏版本。
	VersionID string
	// Group 是实例分组。
	Group string
	// Running 表示该实例当前是否在运行。
	Running bool
	// Dir 是实例目录，用于「打开目录」。
	Dir string
	// ModsDir 是实例 mods 目录，用于导入 mod 与打开目录。
	ModsDir string
	// SavesDir 是实例存档目录。
	SavesDir string
	// Isolated 表示是否版本隔离。
	Isolated bool
	// MemoryMode 是实例内存方案：follow/auto/custom。
	MemoryMode string
	// MemoryMB 是实例自定义最大堆内存（MB）。
	MemoryMB int
	// ModCount 是实例已启用的 mod 文件数。
	ModCount int
	// ModKind 是自动内存档位：modded/optifine/vanilla。
	ModKind string
	// JavaPath 是实例手选 Java；空表示自动。
	JavaPath string
	// GPUPreference 是 GPU 偏好。
	GPUPreference string
	// ExtraJVM 是追加 JVM 参数（空格分隔展示）。
	ExtraJVM string
	// ExtraGame 是追加游戏参数（空格分隔展示）。
	ExtraGame string
	// WindowWidth 与 WindowHeight 是窗口尺寸；0 表示继承全局默认。
	WindowWidth  int
	WindowHeight int
	// Fullscreen 是全屏覆盖；空表示继承全局默认。
	Fullscreen string
	// AutoJoinServer 是启动后自动进入的服务器地址；空表示继承全局默认。
	AutoJoinServer string
}

// LogLine 是一行启动日志。
type LogLine struct {
	// Seq 是递增行号。
	Seq uint64
	// Instance 是产生日志的实例名。
	Instance string
	// Line 是脱敏后的日志文本。
	Line string
}

// CrashView 是一条崩溃摘要。
type CrashView struct {
	// At 是崩溃发生的 Unix 秒时间戳。
	At int64
	// Instance 是崩溃实例名。
	Instance string
	// Reason 是崩溃原因摘要。
	Reason string
	// Cause 是 launch/analysis 的原因分类标识。
	Cause string
	// Evidence 是诊断命中的关键日志/崩溃报告行。
	Evidence []string
	// LogPath 是对应日志文件路径。
	LogPath string
}

// ServerView 是一台服务器及其 Ping 结果。
type ServerView struct {
	// ID 是存储层分配的稳定主键，用于编辑、删除与 Ping 回填。
	ID int64
	// Name 是服务器显示名。
	Name string
	// Addr 是服务器地址。
	Addr string
	// MOTD 是服务器描述。
	MOTD string
	// Version 是服务器版本。
	Version string
	// Online 与 Max 是在线人数与上限。
	Online, Max int
	// LatencyMS 是延迟毫秒数。
	LatencyMS int64
	// Err 是 Ping 失败原因；为空表示最近一次 Ping 成功或尚未 Ping。
	Err string
}

// UpdateView 是可用更新的只读快照。
type UpdateView struct {
	// Available 表示是否存在新版本。
	Available bool
	// Version 是新版本号。
	Version string
	// URL 是下载地址。
	URL string
	// Notes 是更新说明。
	Notes string
	// PublishedAt 是发布时间（Unix 秒）。
	PublishedAt int64
}

// UpdateApplyView 是更新下载与安装流程的只读状态快照。
type UpdateApplyView struct {
	// Active 表示正在下载、校验或安装更新。
	Active bool
	// Stage 是当前阶段，取值见 event.UpdateStage* 常量。
	Stage string
	// Done 与 Total 是下载字节进度；Total 为 0 表示大小未知。
	Done, Total int64
	// SpeedBPS 是下载速度（字节/秒）。
	SpeedBPS float64
	// Ready 表示更新已就绪，等待用户手动重启。
	Ready bool
	// Err 是最近一次安装失败原因；为空表示没有失败。
	Err string
}

// LogRing 是固定容量的日志环形缓冲；纯逻辑，可单测。
//
// 超出容量时丢弃最旧行，保证内存占用恒定且不影响发布方。
type LogRing struct {
	mu       sync.Mutex
	capacity int
	buf      []LogLine
	start    int
	size     int
}

// NewLogRing 创建容量为 capacity 的环形缓冲；容量小于 1 时按 1 处理。
func NewLogRing(capacity int) *LogRing {
	if capacity < 1 {
		capacity = 1
	}
	return &LogRing{capacity: capacity, buf: make([]LogLine, capacity)}
}

// Push 追加一行日志；缓冲满时覆盖最旧行。
func (r *LogRing) Push(line LogLine) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.size < r.capacity {
		r.buf[(r.start+r.size)%r.capacity] = line
		r.size++
		return
	}
	r.buf[r.start] = line
	r.start = (r.start + 1) % r.capacity
}

// Lines 按时间顺序返回全部日志的副本。
func (r *LogRing) Lines() []LogLine {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]LogLine, r.size)
	for i := 0; i < r.size; i++ {
		out[i] = r.buf[(r.start+i)%r.capacity]
	}
	return out
}

// Len 返回当前缓冲的行数。
func (r *LogRing) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.size
}

// Clear 清空缓冲中的全部日志行；容量与实例保持不变。
func (r *LogRing) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf = make([]LogLine, r.capacity)
	r.start = 0
	r.size = 0
}

// SettingsDraft 是设置页的可编辑草稿；数值字段用浮点匹配输入控件。
type SettingsDraft struct {
	// Language 是语言标识。
	Language string
	// ThemeName 是主题名。
	ThemeName string
	// DownloadSource 是下载源标识。
	DownloadSource string
	// DownloadMirrors 是下载镜像列表草稿，按行或逗号分隔。
	DownloadMirrors string
	// AnnouncementURL 是公告文本地址。
	AnnouncementURL string
	// UpdateFeedURL 是稳定版更新清单地址。
	UpdateFeedURL string
	// UpdateDevFeedURL 是开发版更新清单地址。
	UpdateDevFeedURL string
	// UpdateChannel 是更新渠道：stable 或 dev。
	UpdateChannel string
	// UpdatePublicKey 是更新验签公钥。
	UpdatePublicKey string
	// MicrosoftClientID 是微软 OAuth 应用 ID。
	MicrosoftClientID string
	// MicrosoftRedirectURI 是微软 OAuth 本地回环回调地址。
	MicrosoftRedirectURI string
	// JavaPath 是 Java 可执行文件路径。
	JavaPath string
	// PreferMojang 表示优先使用 Mojang 源。
	PreferMojang bool
	// MaxConcurrentDownloads 是最大并发下载数。
	MaxConcurrentDownloads float64
	// MaxConnections 是最大连接数。
	MaxConnections float64
	// SpeedLimitKBps 是限速 KB/s。
	SpeedLimitKBps float64
	// DefaultMemoryMB 是全局默认最大堆内存。
	DefaultMemoryMB float64
	// MemoryMode 是全局内存分配模式。
	MemoryMode string
	// ExtraJVM 是全局额外 JVM 参数。
	ExtraJVM string
	// ExtraGame 是全局额外游戏参数。
	ExtraGame string
	// WindowWidth 与 WindowHeight 是全局默认窗口尺寸。
	WindowWidth  float64
	WindowHeight float64
	// Fullscreen 表示全局默认全屏启动。
	Fullscreen bool
	// AutoJoinServer 是全局默认自动进入的服务器地址；空表示不自动进入。
	AutoJoinServer string
}

// draftFromSettings 把配置快照转成可编辑草稿。
func draftFromSettings(v SettingsView) SettingsDraft {
	mode := v.MemoryMode
	if mode == "" {
		mode = memory.GlobalModeAuto
	}
	memMB := float64(v.DefaultMemoryMB)
	if memMB <= 0 {
		memMB = memory.FallbackMemoryMB
	}
	return SettingsDraft{
		Language:               v.Language,
		ThemeName:              v.ThemeName,
		DownloadSource:         v.DownloadSource,
		DownloadMirrors:        strings.Join(v.DownloadMirrors, "\n"),
		AnnouncementURL:        v.AnnouncementURL,
		UpdateFeedURL:          v.UpdateFeedURL,
		UpdateDevFeedURL:       v.UpdateDevFeedURL,
		UpdateChannel:          v.UpdateChannel,
		UpdatePublicKey:        v.UpdatePublicKey,
		MicrosoftClientID:      v.MicrosoftClientID,
		MicrosoftRedirectURI:   v.MicrosoftRedirectURI,
		JavaPath:               v.JavaPath,
		PreferMojang:           v.PreferMojang,
		MaxConcurrentDownloads: float64(v.MaxConcurrentDownloads),
		MaxConnections:         float64(v.MaxConnections),
		SpeedLimitKBps:         float64(v.SpeedLimitKBps),
		DefaultMemoryMB:        memMB,
		MemoryMode:             mode,
		ExtraJVM:               v.ExtraJVM,
		ExtraGame:              v.ExtraGame,
		WindowWidth:            float64(v.WindowWidth),
		WindowHeight:           float64(v.WindowHeight),
		Fullscreen:             v.Fullscreen,
		AutoJoinServer:         v.AutoJoinServer,
	}
}

// View 把草稿转回配置快照，数值四舍五入取整。
func (d SettingsDraft) View() SettingsView {
	return SettingsView{
		Language:               d.Language,
		ThemeName:              d.ThemeName,
		DownloadSource:         d.DownloadSource,
		DownloadMirrors:        splitSettingsList(d.DownloadMirrors),
		AnnouncementURL:        d.AnnouncementURL,
		UpdateFeedURL:          d.UpdateFeedURL,
		UpdateDevFeedURL:       d.UpdateDevFeedURL,
		UpdateChannel:          d.UpdateChannel,
		UpdatePublicKey:        d.UpdatePublicKey,
		MicrosoftClientID:      d.MicrosoftClientID,
		MicrosoftRedirectURI:   d.MicrosoftRedirectURI,
		JavaPath:               d.JavaPath,
		PreferMojang:           d.PreferMojang,
		MaxConcurrentDownloads: int(math.Round(d.MaxConcurrentDownloads)),
		MaxConnections:         int(math.Round(d.MaxConnections)),
		SpeedLimitKBps:         int(math.Round(d.SpeedLimitKBps)),
		DefaultMemoryMB:        int(math.Round(d.DefaultMemoryMB)),
		MemoryMode:             d.MemoryMode,
		ExtraJVM:               d.ExtraJVM,
		ExtraGame:              d.ExtraGame,
		WindowWidth:            int(math.Round(d.WindowWidth)),
		WindowHeight:           int(math.Round(d.WindowHeight)),
		Fullscreen:             d.Fullscreen,
		AutoJoinServer:         d.AutoJoinServer,
	}
}

// splitSettingsList 解析按行或逗号分隔的列表输入，忽略空白项。
func splitSettingsList(raw string) []string {
	var out []string
	for _, item := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r'
	}) {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// settingsEqual 比较两个设置快照；切片字段需要值相等而不是比较底层指针。
func settingsEqual(a, b SettingsView) bool {
	return reflect.DeepEqual(a, b)
}
