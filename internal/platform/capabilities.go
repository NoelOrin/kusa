package platform

import (
	"context"
	"fmt"
	"strings"
)

// Clipboard 提供系统剪贴板文本读写。
type Clipboard interface {
	GetText(ctx context.Context) (string, error)
	SetText(ctx context.Context, text string) error
}

// FileDialogSpec 描述文件对话框的标题、初始目录和过滤条件。
//
// Filter 支持 Windows 风格 "图片 (*.png;*.jpg)|*.png;*.jpg" 或 "*.png;*.jpg"。
type FileDialogSpec struct {
	Title       string
	DefaultPath string
	Filter      string
}

// FileDialog 提供系统原生文件选择对话框。
type FileDialog interface {
	OpenFile(ctx context.Context, spec FileDialogSpec) (string, error)
	OpenDir(ctx context.Context, spec FileDialogSpec) (string, error)
	SaveFile(ctx context.Context, spec FileDialogSpec) (string, error)
}

// Notifier 发送系统通知。
type Notifier interface {
	Notify(ctx context.Context, title, body string) error
}

// HardwareInfo 是硬件信息快照。
type HardwareInfo struct {
	CPU         string
	Cores       int
	MemoryBytes uint64
	GPU         []string
}

// MemoryInfo 是系统物理内存快照。AvailableBytes 为 0 表示无法取得可用量。
type MemoryInfo struct {
	TotalBytes     uint64
	AvailableBytes uint64
}

// ProxyInfo 是系统代理配置快照。
type ProxyInfo struct {
	HTTP   string
	HTTPS  string
	SOCKS  string
	Bypass []string
}

// SystemInfo 提供硬件、磁盘空间与系统代理信息。
type SystemInfo interface {
	Hardware(ctx context.Context) (HardwareInfo, error)
	// Memory 轻量查询物理内存总量与当前可用量，不依赖 system_profiler 等慢命令。
	Memory(ctx context.Context) (MemoryInfo, error)
	DiskFree(path string) (uint64, error)
	Proxy() (ProxyInfo, error)
}

// GPUPref 表示游戏的 GPU 偏好。
type GPUPref string

const (
	// GPUAuto 沿用系统默认 GPU 选择。
	GPUAuto GPUPref = "auto"
	// GPUHighPerf 请求独立显卡。
	GPUHighPerf GPUPref = "high"
	// GPUIntegrated 请求集成显卡。
	GPUIntegrated GPUPref = "integrated"
)

// GPUPreference 生成需追加到子进程环境的 GPU 偏好变量，不修改全局环境。
type GPUPreference interface {
	LaunchEnv(ctx context.Context, pref GPUPref) ([]string, error)
}

// ScriptSpec 描述待生成的启动脚本。
type ScriptSpec struct {
	Target     string
	Args       []string
	WorkingDir string
}

// ProcessControl 提供进程环境读取、启动脚本生成与残留进程清理。
type ProcessControl interface {
	Environment(ctx context.Context, pid int) ([]string, error)
	// LaunchScript 返回平台原生启动脚本文本（Windows .bat / macOS .sh）。
	LaunchScript(ctx context.Context, spec ScriptSpec) (string, error)
	Cleanup(ctx context.Context, name string) error
	// StartDetachedProcess 启动脱离子进程并返回 PID，供后续停止。
	StartDetachedProcess(ctx context.Context, spec ProcessSpec) (int, error)
	// StopProcess 结束由 StartDetachedProcess 启动的进程；进程已消失时返回 nil。
	StopProcess(ctx context.Context, pid int) error
}

// KeyProtector 用当前用户绑定的系统密钥保护凭据密文。
type KeyProtector interface {
	Protect(plaintext []byte) ([]byte, error)
	Unprotect(ciphertext []byte) ([]byte, error)
}

// SingleInstance 保证同名实例全局唯一。
type SingleInstance interface {
	// Acquire 返回释放函数；已存在实例时返回 ErrAlreadyRunning。
	Acquire(ctx context.Context, name string) (release func() error, err error)
}

// ShortcutSpec 描述桌面快捷方式。
type ShortcutSpec struct {
	Name        string
	Target      string
	Description string
	Icon        string
	Args        []string
}

// Shortcut 创建桌面快捷方式。
type Shortcut interface {
	CreateDesktop(ctx context.Context, spec ShortcutSpec) error
}

// RecycleBin 将文件移入系统回收站/废纸篓。
type RecycleBin interface {
	MoveToTrash(ctx context.Context, path string) error
}

// RegistryJavaReader 读取 Windows 注册表登记的 Java 安装路径。
type RegistryJavaReader interface {
	ReadJavaInstalls(ctx context.Context) ([]string, error)
}

// WinRTNotifier 发送 WinRT Toast 通知。
type WinRTNotifier interface {
	NotifyToast(ctx context.Context, title, body string) error
}

// SignatureInfo 是 macOS 代码签名信息。
type SignatureInfo struct {
	TeamID    string
	Authority string
	Valid     bool
}

// SandboxPathResolver 解析 macOS 沙盒容器路径。
type SandboxPathResolver interface {
	ContainerPaths(ctx context.Context) ([]string, error)
}

// CodeSignatureReader 读取 macOS 代码签名信息。
type CodeSignatureReader interface {
	SignatureInfo(ctx context.Context, path string) (SignatureInfo, error)
}

// unsupportedCapabilities 为所有平台能力提供 ErrUnsupported 默认实现。
//
// 各平台实现只需嵌入它并覆盖本平台支持的能力，避免三处重复空实现。
type unsupportedCapabilities struct{}

var (
	_ OS = unsupportedOS{}
	_ OS = windowsOS{}
	_ OS = darwinOS{}
)

func (unsupportedCapabilities) DataDir() (string, error) { return "", ErrUnsupported }
func (unsupportedCapabilities) OpenURL(context.Context, string) error {
	return ErrUnsupported
}
func (unsupportedCapabilities) RevealInFileManager(context.Context, string) error {
	return ErrUnsupported
}
func (unsupportedCapabilities) DetachProcess(context.Context, ProcessSpec) error {
	return ErrUnsupported
}
func (unsupportedCapabilities) GetText(context.Context) (string, error) { return "", ErrUnsupported }
func (unsupportedCapabilities) SetText(context.Context, string) error   { return ErrUnsupported }
func (unsupportedCapabilities) OpenFile(context.Context, FileDialogSpec) (string, error) {
	return "", ErrUnsupported
}
func (unsupportedCapabilities) OpenDir(context.Context, FileDialogSpec) (string, error) {
	return "", ErrUnsupported
}
func (unsupportedCapabilities) SaveFile(context.Context, FileDialogSpec) (string, error) {
	return "", ErrUnsupported
}
func (unsupportedCapabilities) Notify(context.Context, string, string) error { return ErrUnsupported }
func (unsupportedCapabilities) Hardware(context.Context) (HardwareInfo, error) {
	return HardwareInfo{}, ErrUnsupported
}
func (unsupportedCapabilities) Memory(context.Context) (MemoryInfo, error) {
	return MemoryInfo{}, ErrUnsupported
}
func (unsupportedCapabilities) DiskFree(string) (uint64, error) { return 0, ErrUnsupported }
func (unsupportedCapabilities) Proxy() (ProxyInfo, error)       { return ProxyInfo{}, ErrUnsupported }
func (unsupportedCapabilities) LaunchEnv(context.Context, GPUPref) ([]string, error) {
	return nil, ErrUnsupported
}
func (unsupportedCapabilities) Environment(context.Context, int) ([]string, error) {
	return nil, ErrUnsupported
}
func (unsupportedCapabilities) LaunchScript(context.Context, ScriptSpec) (string, error) {
	return "", ErrUnsupported
}
func (unsupportedCapabilities) Cleanup(context.Context, string) error { return ErrUnsupported }
func (unsupportedCapabilities) StartDetachedProcess(context.Context, ProcessSpec) (int, error) {
	return 0, ErrUnsupported
}
func (unsupportedCapabilities) StopProcess(context.Context, int) error { return ErrUnsupported }
func (unsupportedCapabilities) Protect([]byte) ([]byte, error)         { return nil, ErrUnsupported }
func (unsupportedCapabilities) Unprotect([]byte) ([]byte, error)       { return nil, ErrUnsupported }
func (unsupportedCapabilities) Acquire(context.Context, string) (func() error, error) {
	return nil, ErrUnsupported
}
func (unsupportedCapabilities) CreateDesktop(context.Context, ShortcutSpec) error {
	return ErrUnsupported
}
func (unsupportedCapabilities) MoveToTrash(context.Context, string) error { return ErrUnsupported }
func (unsupportedCapabilities) ReadJavaInstalls(context.Context) ([]string, error) {
	return nil, ErrUnsupported
}
func (unsupportedCapabilities) NotifyToast(context.Context, string, string) error {
	return ErrUnsupported
}
func (unsupportedCapabilities) ContainerPaths(context.Context) ([]string, error) {
	return nil, ErrUnsupported
}
func (unsupportedCapabilities) SignatureInfo(context.Context, string) (SignatureInfo, error) {
	return SignatureInfo{}, ErrUnsupported
}

// validateGPUPref 校验 GPU 偏好枚举范围。
func validateGPUPref(pref GPUPref) error {
	switch pref {
	case GPUAuto, GPUHighPerf, GPUIntegrated:
		return nil
	default:
		return fmt.Errorf("platform: 未知 GPU 偏好 %q", pref)
	}
}

// parseFileDialogFilter 提取过滤条件中的扩展名列表（大写）。
//
// 返回 nil 表示不限定扩展名。
func parseFileDialogFilter(filter string) []string {
	var exts []string
	seen := make(map[string]bool)
	for _, segment := range strings.Split(filter, "|") {
		if start := strings.IndexByte(segment, '('); start >= 0 {
			if end := strings.IndexByte(segment[start:], ')'); end >= 0 {
				segment = segment[:start] + segment[start+end+1:]
			}
		}
		for _, field := range strings.FieldsFunc(segment, func(r rune) bool {
			return r == ';' || r == ',' || r == ' '
		}) {
			field = strings.TrimSpace(field)
			if !strings.HasPrefix(field, "*.") {
				continue
			}
			ext := strings.ToUpper(strings.TrimPrefix(field, "*."))
			if ext == "" || ext == "*" || !isAlphaNum(ext) || seen[ext] {
				continue
			}
			seen[ext] = true
			exts = append(exts, ext)
		}
	}
	return exts
}

// isAlphaNum 判断扩展名字符串是否只含字母与数字。
func isAlphaNum(s string) bool {
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return s != ""
}

// windowsDialogFilter 将简单 glob 过滤条件补成 WinForms 的 "名称|模式" 形式。
func windowsDialogFilter(filter string) string {
	if strings.Contains(filter, "|") {
		return filter
	}
	if filter == "" {
		return "所有文件 (*.*)|*.*"
	}
	return "文件 (" + filter + ")|" + filter
}

// findAppBundle 返回路径所属的 .app 应用包根目录；非应用包返回空字符串。
func findAppBundle(path string) string {
	clean := strings.TrimRight(path, "\\/")
	for {
		if strings.HasSuffix(strings.ToLower(clean), ".app") {
			return clean
		}
		idx := strings.LastIndexAny(clean, "\\/")
		if idx < 0 {
			return ""
		}
		clean = clean[:idx]
	}
}
