// Package platform 抽象 kusa 依赖的操作系统能力。
//
// 每个能力是一个小接口，由各平台分别实现；上层只依赖接口，不判断 GOOS。
package platform

import (
	"context"
	"errors"
)

var (
	// ErrUnsupported 表示当前平台没有该能力。
	ErrUnsupported = errors.New("platform: 当前平台不支持该能力")
	// ErrAlreadyRunning 表示指定名称的 kusa 实例已在运行。
	ErrAlreadyRunning = errors.New("platform: kusa 已在运行")
	// ErrDialogCanceled 表示用户在文件对话框中取消。
	ErrDialogCanceled = errors.New("platform: 用户取消对话框")
	// errRegistryNotFound 表示注册表键或值不存在。
	errRegistryNotFound = errors.New("platform: 注册表项不存在")
)

// OS 是一个平台的全部能力。未实现的能力返回 ErrUnsupported。
type OS interface {
	// Name 返回平台标识，如 "windows"、"darwin"。
	Name() string
	// DataDir 返回应用数据根目录，调用方在其下自行分层。
	DataDir() (string, error)
	// OpenURL 用系统默认程序打开链接。
	OpenURL(ctx context.Context, url string) error
	// RevealInFileManager 在文件管理器中定位路径。
	RevealInFileManager(ctx context.Context, path string) error
	// DetachProcess 启动一个与 kusa 生命周期解耦的子进程。
	DetachProcess(ctx context.Context, spec ProcessSpec) error
	Clipboard
	FileDialog
	Notifier
	SystemInfo
	GPUPreference
	ProcessControl
	KeyProtector
	SingleInstance
	Shortcut
	RecycleBin
	RegistryJavaReader
	WinRTNotifier
	SandboxPathResolver
	CodeSignatureReader
}

// ProcessSpec 描述一个待启动的子进程。
type ProcessSpec struct {
	// Path 是可执行文件的绝对路径。
	Path string
	// Args 按调用顺序传入。
	Args []string
	// Dir 是工作目录，空表示继承当前进程。
	Dir string
	// Env 是追加的环境变量，形如 "KEY=VALUE"。
	Env []string
	// HideWindow 隐藏子进程窗口，仅 Windows 生效。
	HideWindow bool
}
