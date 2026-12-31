// Package config 是 kusa 的唯一配置源。
//
// 规则：配置只在这里定义、只在 Load 里校验与迁移；其余包接收 Launcher，
// 不自己读环境变量，也不自己解析文件。凭据只进 secrets/，不进明文配置。
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/NoelOrin/kusa/internal/serveraddr"
	"github.com/NoelOrin/kusa/internal/theme"
)

// Launcher 是启动器的全局配置。
type Launcher struct {
	// DownloadSource 是版本与资源文件的镜像源标识。
	DownloadSource string `json:"downloadSource"`
	// JavaPath 是手选 Java 可执行文件的路径；空表示自动探测。
	JavaPath string `json:"javaPath"`
	// JavaPaths 是用户手动添加的 Java 可执行文件路径，供探测与管理页展示。
	JavaPaths []string `json:"javaPaths,omitempty"`
	// MaxConcurrentDownloads 控制并发下载数。
	MaxConcurrentDownloads int `json:"maxConcurrentDownloads"`
	// Language 是界面语言标识。
	Language string `json:"language"`
	// Theme 是启用的主题规格，Name 作为自定义主题名索引。
	Theme theme.Theme `json:"theme"`
	// PreferMojang 表示优先使用 Mojang 官方源而非镜像源。
	PreferMojang bool `json:"preferMojang"`
	// DownloadMirrors 是按优先级排列的下载镜像 URL。
	DownloadMirrors []string `json:"downloadMirrors,omitempty"`
	// MaxConnections 控制单一下载的最大连接数；0 表示不限制。
	MaxConnections int `json:"maxConnections"`
	// SpeedLimitKBps 是下载限速（KB/s）；0 表示不限速。
	SpeedLimitKBps int `json:"speedLimitKBps"`
	// UpdateFeedURL 是稳定版更新清单地址；空表示使用内置 GitHub Releases 源。
	UpdateFeedURL string `json:"updateFeedURL,omitempty"`
	// UpdateDevFeedURL 是开发版更新清单地址；空表示使用内置 GitHub Releases 源。
	UpdateDevFeedURL string `json:"updateDevFeedURL,omitempty"`
	// UpdateChannel 是更新渠道：stable（默认）或 dev。
	UpdateChannel string `json:"updateChannel,omitempty"`
	// UpdatePublicKey 是更新包签名验签公钥；空表示不做签名校验。
	UpdatePublicKey string `json:"updatePublicKey,omitempty"`
	// AnnouncementURL 是公告文本地址；空表示不拉取公告。
	AnnouncementURL string `json:"announcementURL,omitempty"`
	// Launch 是全局默认启动参数；实例中非零/非空的同名字段覆盖这里的值。
	Launch LaunchDefaults `json:"launch"`
	// Manage 是管理页配置：源策略、下载行为与社区设置。
	Manage GameManageSettings `json:"manage"`
	// Network 是代理与 DNS 配置。
	Network NetworkSettings `json:"network"`
	// UI 是界面与体验配置。
	UI UISettings `json:"ui"`
	// Log 是日志级别与磁盘保留策略。
	Log LogSettings `json:"log"`
}

// LaunchDefaults 是全局默认启动参数。
//
// 字段的零值表示不指定：窗口为 0 时不传尺寸，额外参数为空时不追加。
// 内存由 MemoryMode 与 MemoryMB 共同决定：自动模式忽略 MemoryMB，
// 手动模式使用 MemoryMB；实例设置中非零/非空的字段覆盖这里的值，
// 内存另由实例内存方案（跟随全局/自动/自定义）统一解析。
type LaunchDefaults struct {
	// MemoryMode 是全局内存分配模式：auto（默认）或 manual。
	MemoryMode string `json:"memoryMode"`
	// MemoryMB 是手动模式下的最大堆内存（MB），自动模式下保留作为切回手动时的默认值。
	MemoryMB int `json:"memoryMB"`
	// ExtraJVM 是额外 JVM 参数。
	ExtraJVM []string `json:"extraJvm,omitempty"`
	// ExtraGame 是额外游戏参数。
	ExtraGame []string `json:"extraGame,omitempty"`
	// WindowWidth 与 WindowHeight 是游戏窗口尺寸；0 表示使用游戏默认。
	WindowWidth  int `json:"windowWidth"`
	WindowHeight int `json:"windowHeight"`
	// Fullscreen 表示以全屏启动。
	Fullscreen bool `json:"fullscreen"`
	// AutoJoinServer 是启动后自动进入的服务器地址 host[:port]；空表示不自动进入。
	AutoJoinServer string `json:"autoJoinServer,omitempty"`
	// MemoryInitialMB 是初始堆内存（-Xms，MB）；0 表示不指定。
	MemoryInitialMB int `json:"memoryInitialMB,omitempty"`
	// LockMemory 表示锁定内存分配（-Xms 等于 -Xmx）。
	LockMemory bool `json:"lockMemory,omitempty"`
	// CustomInfo 是实例自定义信息（显示在实例列表/概览）。
	CustomInfo string `json:"customInfo,omitempty"`
	// PreLaunchCommand 是启动前执行的命令；空表示不执行。
	PreLaunchCommand string `json:"preLaunchCommand,omitempty"`
	// PreLaunchWait 表示等待启动前命令执行完成再启动游戏。
	PreLaunchWait bool `json:"preLaunchWait,omitempty"`
	// ProcessPriority 是游戏进程优先级：normal/belowNormal/aboveNormal/high/realtime。
	ProcessPriority string `json:"processPriority,omitempty"`
	// IPStack 是 IP 协议偏好：default/ipv4/ipv6。
	IPStack string `json:"ipStack,omitempty"`
	// LauncherVisibility 是启动游戏后的启动器可见性：keep/close/hideAndReopen/minimizeAndReopen。
	LauncherVisibility string `json:"launcherVisibility,omitempty"`
	// DisableCrashAnalysis 表示禁用自动崩溃分析。
	DisableCrashAnalysis bool `json:"disableCrashAnalysis,omitempty"`
	// WindowTitle 是游戏窗口标题模板；空表示保持默认。
	WindowTitle string `json:"windowTitle,omitempty"`
	// MsAuthFlow 是正版（Microsoft）验证方式：authcode 授权代码流 / devicecode 设备代码流；空按设备代码流。
	MsAuthFlow string `json:"msAuthFlow,omitempty"`
}

// 正版（Microsoft）验证方式。
const (
	// MsAuthFlowAuthCode 是授权代码流（浏览器授权 + 本地回环回调）。
	MsAuthFlowAuthCode = "authcode"
	// MsAuthFlowDeviceCode 是设备代码流（在网页输入设备代码）。
	MsAuthFlowDeviceCode = "devicecode"
)

// EffectiveMsAuthFlow 返回生效的正版验证方式；未设置时默认设备代码流。
func (l LaunchDefaults) EffectiveMsAuthFlow() string {
	if l.MsAuthFlow == "" {
		return MsAuthFlowDeviceCode
	}
	return l.MsAuthFlow
}

// DefaultLaunch 返回全局默认启动参数：自动分配内存、2 GB 手动内存档位与 Minecraft 默认窗口尺寸。
func DefaultLaunch() LaunchDefaults {
	return LaunchDefaults{MemoryMode: MemoryModeAuto, MemoryMB: 2048, WindowWidth: 854, WindowHeight: 480}
}

// EffectiveMemoryMode 返回生效的全局内存模式；旧配置缺少字段时按自动处理。
func (l LaunchDefaults) EffectiveMemoryMode() string {
	if l.MemoryMode == "" {
		return MemoryModeAuto
	}
	return l.MemoryMode
}

// 更新渠道取值。
const (
	UpdateChannelStable = "stable"
	UpdateChannelDev    = "dev"
)

// EffectiveUpdateChannel 返回生效的更新渠道；旧配置缺少字段时按稳定版处理。
func (c Launcher) EffectiveUpdateChannel() string {
	if c.UpdateChannel == UpdateChannelDev {
		return UpdateChannelDev
	}
	return UpdateChannelStable
}

// Default 返回一份可用的默认配置。
func Default() Launcher {
	return Launcher{
		UpdateChannel:          UpdateChannelStable,
		DownloadSource:         SourceOfficial,
		MaxConcurrentDownloads: 8,
		Language:               LangChinese,
		Theme:                  theme.Launcher(),
		MaxConnections:         8,
		Launch:                 DefaultLaunch(),
		Manage:                 DefaultGameManageSettings(),
		Network:                DefaultNetworkSettings(),
		UI:                     DefaultUISettings(),
		Log:                    DefaultLogSettings(),
	}
}

// Load 读取 root 下的配置并与默认值合并，返回校验通过的配置。
//
// 文件不存在时返回默认配置而非错误：首次启动没有配置文件是正常路径。
// 旧格式迁移也在这一入口完成，并在覆盖前写出 .bak 备份。
func Load(root string) (Launcher, error) {
	cfg := Default()
	path := filepath.Join(root, FileName)

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, cfg.Validate()
		}
		return Launcher{}, fmt.Errorf("config: 读取 %s 失败: %w", path, err)
	}

	body, migrated, err := migrate(root, data)
	if err != nil {
		return Launcher{}, err
	}
	// 配置里显式给出 theme 时不继承默认主题的其他字段，避免覆盖语义混乱。
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(body, &keys); err != nil {
		return Launcher{}, fmt.Errorf("config: 解析 %s 失败: %w", path, err)
	}
	if _, ok := keys["theme"]; ok {
		cfg.Theme = theme.Theme{}
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Launcher{}, fmt.Errorf("config: 解析 %s 失败: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return Launcher{}, fmt.Errorf("config: %s 校验失败: %w", path, err)
	}
	if migrated {
		if err := Save(root, cfg); err != nil {
			return Launcher{}, err
		}
	}
	return cfg, nil
}

// Save 校验并原子写入配置，是配置落盘的唯一入口。
func Save(root string, cfg Launcher) error {
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("config: 校验失败: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("config: 序列化失败: %w", err)
	}
	return writeFileAtomic(root, FileName, append(data, '\n'), 0o644)
}

// writeFileAtomic 在 dir 下写临时文件后 rename，保证落盘原子性。
func writeFileAtomic(dir, name string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(dir, "."+name+"-*.tmp")
	if err != nil {
		return fmt.Errorf("config: 创建临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("config: 写入临时文件失败: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return fmt.Errorf("config: 设置文件权限失败: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("config: 同步临时文件失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("config: 关闭临时文件失败: %w", err)
	}
	if err := os.Rename(tmpName, filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("config: 替换 %s 失败: %w", name, err)
	}
	return nil
}

// Validate 校验配置自洽。这是唯一校验点。
func (c Launcher) Validate() error {
	if !isKnown(c.DownloadSource, downloadSources) {
		return fmt.Errorf("downloadSource %q 不是已知来源（可选：%s）", c.DownloadSource, strings.Join(downloadSources, ", "))
	}
	if !isKnown(c.Language, languages) {
		return fmt.Errorf("language %q 不是已知语言（可选：%s）", c.Language, strings.Join(languages, ", "))
	}
	if c.MaxConcurrentDownloads < 1 {
		return fmt.Errorf("maxConcurrentDownloads 必须为正数，当前 %d", c.MaxConcurrentDownloads)
	}
	if c.MaxConnections < 0 {
		return fmt.Errorf("maxConnections 不能为负数，当前 %d", c.MaxConnections)
	}
	if c.SpeedLimitKBps < 0 {
		return fmt.Errorf("speedLimitKBps 不能为负数，当前 %d", c.SpeedLimitKBps)
	}
	for _, p := range c.JavaPaths {
		if strings.TrimSpace(p) == "" {
			return fmt.Errorf("javaPaths 不能包含空路径")
		}
	}
	for _, mirror := range c.DownloadMirrors {
		if err := validateHTTPURL(mirror); err != nil {
			return fmt.Errorf("downloadMirrors %q 非法: %w", mirror, err)
		}
	}
	if c.UpdateFeedURL != "" {
		if err := validateHTTPURL(c.UpdateFeedURL); err != nil {
			return fmt.Errorf("updateFeedURL %q 非法: %w", c.UpdateFeedURL, err)
		}
	}
	if c.UpdateDevFeedURL != "" {
		if err := validateHTTPURL(c.UpdateDevFeedURL); err != nil {
			return fmt.Errorf("updateDevFeedURL %q 非法: %w", c.UpdateDevFeedURL, err)
		}
	}
	if c.UpdateChannel != "" && c.UpdateChannel != UpdateChannelStable && c.UpdateChannel != UpdateChannelDev {
		return fmt.Errorf("updateChannel %q 不是已知渠道（可选：%s, %s）", c.UpdateChannel, UpdateChannelStable, UpdateChannelDev)
	}
	if c.AnnouncementURL != "" {
		if err := validateHTTPURL(c.AnnouncementURL); err != nil {
			return fmt.Errorf("announcementURL %q 非法: %w", c.AnnouncementURL, err)
		}
	}
	if err := c.Launch.Validate(); err != nil {
		return fmt.Errorf("launch 校验失败: %w", err)
	}
	if err := c.Manage.Validate(); err != nil {
		return fmt.Errorf("manage 校验失败: %w", err)
	}
	if err := c.Network.Validate(); err != nil {
		return fmt.Errorf("network 校验失败: %w", err)
	}
	if err := c.UI.Validate(); err != nil {
		return fmt.Errorf("ui 校验失败: %w", err)
	}
	if err := c.Log.Validate(); err != nil {
		return fmt.Errorf("log 校验失败: %w", err)
	}
	if err := c.Theme.Validate(); err != nil {
		return fmt.Errorf("theme 校验失败: %w", err)
	}
	return nil
}

// Validate 校验全局默认启动参数。
func (l LaunchDefaults) Validate() error {
	if l.MemoryMB < 0 {
		return fmt.Errorf("memoryMB 不能为负数，当前 %d", l.MemoryMB)
	}
	mode := l.EffectiveMemoryMode()
	if !isKnown(mode, memoryModes) {
		return fmt.Errorf("memoryMode %q 不是已知模式（可选：%s）", l.MemoryMode, strings.Join(memoryModes, ", "))
	}
	if mode == MemoryModeManual && (l.MemoryMB < MinMemoryMB || l.MemoryMB > MaxMemoryMB) {
		return fmt.Errorf("手动内存必须在 %d-%d MB 之间，当前 %d", MinMemoryMB, MaxMemoryMB, l.MemoryMB)
	}
	if l.MemoryMB > MaxMemoryMB {
		return fmt.Errorf("memoryMB 不能超过 %d MB，当前 %d", MaxMemoryMB, l.MemoryMB)
	}
	if l.WindowWidth < 0 || l.WindowHeight < 0 {
		return fmt.Errorf("windowWidth/windowHeight 不能为负数，当前 %d/%d", l.WindowWidth, l.WindowHeight)
	}
	if (l.WindowWidth == 0) != (l.WindowHeight == 0) {
		return fmt.Errorf("windowWidth 与 windowHeight 必须同时为 0 或同时为正，当前 %d/%d", l.WindowWidth, l.WindowHeight)
	}
	if l.AutoJoinServer != "" {
		if _, _, err := serveraddr.Parse(l.AutoJoinServer); err != nil {
			return fmt.Errorf("autoJoinServer %q 非法: %w", l.AutoJoinServer, err)
		}
	}
	if l.MemoryInitialMB != 0 && (l.MemoryInitialMB < MinMemoryMB || l.MemoryInitialMB > MaxMemoryMB) {
		return fmt.Errorf("memoryInitialMB 必须在 %d-%d MB 之间，当前 %d", MinMemoryMB, MaxMemoryMB, l.MemoryInitialMB)
	}
	if p := l.EffectiveProcessPriority(); !isKnown(p, []string{"normal", "belowNormal", "aboveNormal", "high", "realtime"}) {
		return fmt.Errorf("processPriority %q 非法", l.ProcessPriority)
	}
	if f := l.MsAuthFlow; f != "" && f != MsAuthFlowAuthCode && f != MsAuthFlowDeviceCode {
		return fmt.Errorf("msAuthFlow %q 不是已知方式（可选：%s, %s）", f, MsAuthFlowAuthCode, MsAuthFlowDeviceCode)
	}
	if s := l.EffectiveIPStack(); !isKnown(s, []string{"default", "ipv4", "ipv6"}) {
		return fmt.Errorf("ipStack %q 非法", l.IPStack)
	}
	if v := l.EffectiveLauncherVisibility(); !isKnown(v, []string{"keep", "hideAndReopen", "minimizeAndReopen"}) {
		return fmt.Errorf("launcherVisibility %q 非法", l.LauncherVisibility)
	}
	return nil
}

// EffectiveProcessPriority 返回生效的进程优先级。
func (l LaunchDefaults) EffectiveProcessPriority() string {
	if l.ProcessPriority == "" {
		return "normal"
	}
	return l.ProcessPriority
}

// EffectiveIPStack 返回生效的 IP 协议偏好。
func (l LaunchDefaults) EffectiveIPStack() string {
	if l.IPStack == "" {
		return "default"
	}
	return l.IPStack
}

// EffectiveLauncherVisibility 返回生效的启动器可见性策略。
func (l LaunchDefaults) EffectiveLauncherVisibility() string {
	if l.LauncherVisibility == "" {
		return "keep"
	}
	return l.LauncherVisibility
}

func validateHTTPURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("需要带主机的 http/https URL")
	}
	return nil
}

func isKnown(v string, known []string) bool {
	for _, k := range known {
		if v == k {
			return true
		}
	}
	return false
}
