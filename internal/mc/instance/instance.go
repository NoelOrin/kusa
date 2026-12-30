// Package instance 管理游戏实例。
//
// 实例 = 一个独立的游戏目录 + 一份配置。「版本隔离」让不同实例
// 各自拥有 mods/saves/config，互不污染；这里把它建模成 Instance 的目录布局。
package instance

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/serveraddr"
)

// 实例名允许任意语言的文字（中文实例名是常见用法），但排除跨平台的危险字符：
// Windows 禁止 \ / : * ? " < > | 与控制字符，这些在 macOS/Linux 也一并禁掉，
// 避免同一份配置跨平台失效。首字符同样受限，禁止以空白或点开头。
var strictNamePattern = regexp.MustCompile(`^[^\s.\\/:*?"<>|\x00-\x1f][^\\/:*?"<>|\x00-\x1f]*$`)

var (
	// ErrInvalidName 表示实例名不合法（含路径分隔符、控制字符等）。
	ErrInvalidName = errors.New("instance: 实例名非法")
	// ErrNotFound 表示实例不存在。
	ErrNotFound = errors.New("instance: 实例不存在")
	// ErrDuplicate 表示目标实例名已被占用。
	ErrDuplicate = errors.New("instance: 实例已存在")
	// ErrCorruptMetadata 表示 instance.json 缺失、非法或结构不合法。
	ErrCorruptMetadata = errors.New("instance: 实例元数据损坏")
)

// Instance 是一个游戏实例。
type Instance struct {
	// Name 是实例名，唯一。
	Name string
	// VersionID 是所运行的版本 id，对应 versions/<id>。
	VersionID string
	// Isolated 表示是否版本隔离（独立 mods/saves/config 目录）。
	Isolated bool
	// MemoryMode 是实例内存方案：follow/auto/custom；旧数据为空时按 MemoryMB 推断。
	MemoryMode string `json:"memoryMode,omitempty"`
	// MemoryMB 是自定义最大堆内存（MB）；自定义方案下必须为正。
	MemoryMB int
	// JavaPath 是手选 Java；空表示自动。
	JavaPath string
	// GPUPreference 是该实例的 GPU 偏好；零值为自动。
	GPUPreference platform.GPUPref
	// ExtraJVM 是追加的 JVM 参数；空表示继承全局默认。
	ExtraJVM []string
	// ExtraGame 是追加的游戏参数；空表示继承全局默认。
	ExtraGame []string
	// WindowWidth 与 WindowHeight 是该实例的窗口尺寸；0 表示继承全局默认。
	WindowWidth  int
	WindowHeight int
	// Fullscreen 是该实例的全屏覆盖；nil 表示继承全局默认。
	Fullscreen *bool
	// AutoJoinServer 是启动后自动进入的服务器地址 host[:port]；空表示继承全局默认。
	AutoJoinServer string
	// MemoryInitialMB 是初始堆内存覆盖（-Xms，MB）；0 表示继承全局默认。
	MemoryInitialMB int
	// LockMemory 是锁定内存分配覆盖（-Xms=-Xmx）；nil 表示继承全局默认。
	LockMemory *bool
	// CustomInfo 是自定义信息（实例描述）；空表示继承全局默认。
	CustomInfo string
	// PreLaunchCommand 是启动前命令覆盖；空表示继承全局默认。
	PreLaunchCommand string
	// PreLaunchWait 是等待启动前命令完成覆盖；nil 表示继承全局默认。
	PreLaunchWait *bool
	// ProcessPriority 是进程优先级覆盖；空表示继承全局默认。
	ProcessPriority string
	// IPStack 是 IP 协议偏好覆盖；空表示继承全局默认。
	IPStack string
	// WindowTitle 是游戏窗口标题覆盖；空表示继承全局默认。
	WindowTitle string
	// DisableCrashAnalysis 是禁用自动崩溃分析覆盖；nil 表示继承全局默认。
	DisableCrashAnalysis *bool
	// Icon 是图标相对路径，空表示默认图标。
	Icon string
	// CreatedAt 是创建时间。
	CreatedAt time.Time
	// UpdatedAt 是最近一次保存时间。
	UpdatedAt time.Time
}

// EffectiveMemoryMode 返回实例实际生效的内存方案。
//
// 兼容旧实例：缺少 memoryMode 时，MemoryMB > 0 视为自定义，否则跟随全局。
func (i Instance) EffectiveMemoryMode() string {
	switch i.MemoryMode {
	case memory.InstanceFollow, memory.InstanceAuto, memory.InstanceCustom:
		return i.MemoryMode
	}
	if i.MemoryMB > 0 {
		return memory.InstanceCustom
	}
	return memory.InstanceFollow
}

// Validate 校验实例字段。
func (i Instance) Validate() error {
	if err := validateName(i.Name); err != nil {
		return err
	}
	if strings.TrimSpace(i.VersionID) == "" {
		return fmt.Errorf("instance: %w: 实例 %q 缺少版本 id", ErrInvalidName, i.Name)
	}
	if i.MemoryMB < 0 {
		return fmt.Errorf("instance: %w: 实例 %q 内存不能为负", ErrInvalidName, i.Name)
	}
	if i.MemoryMB > memory.MaxMemoryMB {
		return fmt.Errorf("instance: %w: 实例 %q 内存不能超过 %d MB", ErrInvalidName, i.Name, memory.MaxMemoryMB)
	}
	switch i.MemoryMode {
	case "", memory.InstanceFollow, memory.InstanceAuto, memory.InstanceCustom:
	default:
		return fmt.Errorf("instance: %w: 实例 %q 的内存方案 %q 非法", ErrInvalidName, i.Name, i.MemoryMode)
	}
	if i.EffectiveMemoryMode() == memory.InstanceCustom && (i.MemoryMB < memory.MinMemoryMB || i.MemoryMB > memory.MaxMemoryMB) {
		return fmt.Errorf("instance: %w: 实例 %q 自定义内存必须在 %d-%d MB 之间，当前 %d", ErrInvalidName, i.Name, memory.MinMemoryMB, memory.MaxMemoryMB, i.MemoryMB)
	}
	if i.WindowWidth < 0 || i.WindowHeight < 0 {
		return fmt.Errorf("instance: %w: 实例 %q 窗口尺寸不能为负", ErrInvalidName, i.Name)
	}
	if (i.WindowWidth == 0) != (i.WindowHeight == 0) {
		return fmt.Errorf("instance: %w: 实例 %q 窗口宽高必须同时为 0 或同时为正", ErrInvalidName, i.Name)
	}
	if i.AutoJoinServer != "" {
		if _, _, err := serveraddr.Parse(i.AutoJoinServer); err != nil {
			return fmt.Errorf("instance: %w: 实例 %q 的自动进入服务器地址非法: %v", ErrInvalidName, i.Name, err)
		}
	}
	if i.MemoryInitialMB != 0 && (i.MemoryInitialMB < memory.MinMemoryMB || i.MemoryInitialMB > memory.MaxMemoryMB) {
		return fmt.Errorf("instance: %w: 实例 %q 初始内存必须在 %d-%d MB 之间，当前 %d", ErrInvalidName, i.Name, memory.MinMemoryMB, memory.MaxMemoryMB, i.MemoryInitialMB)
	}
	if i.ProcessPriority != "" {
		switch i.ProcessPriority {
		case "normal", "belowNormal", "aboveNormal", "high", "realtime":
		default:
			return fmt.Errorf("instance: %w: 实例 %q 的进程优先级 %q 非法", ErrInvalidName, i.Name, i.ProcessPriority)
		}
	}
	if i.IPStack != "" {
		switch i.IPStack {
		case "default", "ipv4", "ipv6":
		default:
			return fmt.Errorf("instance: %w: 实例 %q 的 IP 协议偏好 %q 非法", ErrInvalidName, i.Name, i.IPStack)
		}
	}
	switch i.GPUPreference {
	case "", platform.GPUAuto, platform.GPUHighPerf, platform.GPUIntegrated:
	default:
		return fmt.Errorf("instance: %w: 实例 %q 的 GPU 偏好 %q 非法", ErrInvalidName, i.Name, i.GPUPreference)
	}
	return nil
}

// validateName 校验实例名（它同时是目录名）。
func validateName(name string) error {
	if !strictNamePattern.MatchString(name) {
		return fmt.Errorf("instance: %w: %q 只能含文字、数字与空格 _ . -，且不能以点或空白开头", ErrInvalidName, name)
	}
	return nil
}

// ValidateName 校验实例名是否符合目录命名规则。
func ValidateName(name string) error { return validateName(name) }

// Layout 描述一个实例在磁盘上的目录。
type Layout struct {
	// Root 是实例根目录。
	Root string
	// GameDir 是游戏工作目录（对应 -Duser.dir / gameDir）。
	GameDir string
	// ModsDir 是 mod 目录。
	ModsDir string
	// SavesDir 是存档目录。
	SavesDir string
}

// sharedDirNames 是非隔离实例与根目录共享、因而不算实例的目录名。
var sharedDirNames = map[string]bool{
	"mods":   true,
	"saves":  true,
	"config": true,
	"logs":   true,
}

// LayoutFor 计算实例的目录布局。
//
// 隔离实例：根目录直接作为游戏目录，mods/saves 在根下。
// 非隔离实例：共享根下的 mods/saves，避免每个实例复制一份资源。
func LayoutFor(root string, i Instance) Layout {
	if i.Isolated {
		return Layout{
			Root:     root,
			GameDir:  root,
			ModsDir:  filepath.Join(root, "mods"),
			SavesDir: filepath.Join(root, "saves"),
		}
	}
	shared := filepath.Dir(root)
	return Layout{
		Root:     root,
		GameDir:  shared,
		ModsDir:  filepath.Join(shared, "mods"),
		SavesDir: filepath.Join(shared, "saves"),
	}
}

// EnsureLayout 创建布局所需的目录。
func EnsureLayout(l Layout) error {
	for _, dir := range []string{l.GameDir, l.ModsDir, l.SavesDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("instance: 创建目录 %s 失败: %w", dir, err)
		}
	}
	return nil
}

// List 列出 instancesRoot 下的全部实例，按名称排序。
func List(instancesRoot string) ([]Instance, error) {
	entries, err := os.ReadDir(instancesRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("instance: 读取 %s 失败: %w", instancesRoot, err)
	}

	out := make([]Instance, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		out = append(out, Instance{Name: e.Name(), Isolated: true})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out, nil
}
