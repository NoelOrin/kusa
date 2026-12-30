package platform

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
)

// windowsOS 实现 Windows 能力。
//
// 本类型在所有平台上都要可编译（detect.go 需要引用它），
// 具体行为只在 Windows 上可用，其余平台统一返回 ErrUnsupported。
type windowsOS struct{ unsupportedCapabilities }

func (windowsOS) Name() string { return "windows" }

func (windowsOS) DataDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "kusa"), nil
}

func (windowsOS) OpenURL(ctx context.Context, url string) error {
	return exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func (windowsOS) RevealInFileManager(ctx context.Context, path string) error {
	return exec.CommandContext(ctx, "explorer", "/select,", path).Start()
}

func (windowsOS) DetachProcess(ctx context.Context, spec ProcessSpec) error {
	return detach(ctx, spec)
}

func (windowsOS) GetText(ctx context.Context) (string, error) {
	if err := guardOS("windows"); err != nil {
		return "", err
	}
	return winClipboardGet()
}

func (windowsOS) SetText(ctx context.Context, text string) error {
	if err := guardOS("windows"); err != nil {
		return err
	}
	return winClipboardSet(text)
}

func (windowsOS) OpenFile(ctx context.Context, spec FileDialogSpec) (string, error) {
	return powershellDialog(ctx, "file", spec)
}

func (windowsOS) OpenDir(ctx context.Context, spec FileDialogSpec) (string, error) {
	return powershellDialog(ctx, "dir", spec)
}

func (windowsOS) SaveFile(ctx context.Context, spec FileDialogSpec) (string, error) {
	return powershellDialog(ctx, "save", spec)
}

func (windowsOS) Notify(ctx context.Context, title, body string) error {
	return windowsToast(ctx, title, body)
}

func (windowsOS) NotifyToast(ctx context.Context, title, body string) error {
	return windowsToast(ctx, title, body)
}

func (windowsOS) Hardware(ctx context.Context) (HardwareInfo, error) {
	return windowsHardware(ctx)
}

func (windowsOS) Memory(context.Context) (MemoryInfo, error) {
	return winMemoryInfo()
}

func (windowsOS) DiskFree(path string) (uint64, error) {
	if err := guardOS("windows"); err != nil {
		return 0, err
	}
	return winDiskFree(path)
}

func (windowsOS) Proxy() (ProxyInfo, error) {
	return windowsProxy()
}

func (windowsOS) LaunchEnv(ctx context.Context, pref GPUPref) ([]string, error) {
	return gpuLaunchEnv("windows", ctx, pref)
}

func (windowsOS) Environment(ctx context.Context, pid int) ([]string, error) {
	if err := guardOS("windows"); err != nil {
		return nil, err
	}
	return winProcessEnvironment(pid)
}

func (windowsOS) LaunchScript(ctx context.Context, spec ScriptSpec) (string, error) {
	return launchScriptFor("windows", spec)
}

func (windowsOS) Cleanup(ctx context.Context, name string) error {
	return cleanupProcess(ctx, "windows", name)
}

func (windowsOS) StartDetachedProcess(ctx context.Context, spec ProcessSpec) (int, error) {
	if err := guardOS("windows"); err != nil {
		return 0, err
	}
	return startDetachedProcess(spec)
}

func (windowsOS) StopProcess(ctx context.Context, pid int) error {
	if err := guardOS("windows"); err != nil {
		return err
	}
	return stopDetachedProcess(ctx, pid)
}

func (windowsOS) Protect(plaintext []byte) ([]byte, error) {
	if err := guardOS("windows"); err != nil {
		return nil, err
	}
	return winDPAPIProtect(plaintext)
}

func (windowsOS) Unprotect(blob []byte) ([]byte, error) {
	if err := guardOS("windows"); err != nil {
		return nil, err
	}
	return winDPAPIUnprotect(blob)
}

func (windowsOS) Acquire(ctx context.Context, name string) (func() error, error) {
	if err := guardOS("windows"); err != nil {
		return nil, err
	}
	return winAcquireMutex(name)
}

func (windowsOS) CreateDesktop(ctx context.Context, spec ShortcutSpec) error {
	return windowsDesktopShortcut(ctx, spec)
}

func (windowsOS) MoveToTrash(ctx context.Context, path string) error {
	if err := guardOS("windows"); err != nil {
		return err
	}
	return winRecycle(path)
}

func (windowsOS) ReadJavaInstalls(ctx context.Context) ([]string, error) {
	return windowsRegistryJavaInstalls(ctx)
}
