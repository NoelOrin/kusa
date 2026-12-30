package platform

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
)

// darwinOS 实现 macOS 能力，其余平台统一返回 ErrUnsupported。
type darwinOS struct{ unsupportedCapabilities }

func (darwinOS) Name() string { return "darwin" }

func (darwinOS) DataDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "kusa"), nil
}

func (darwinOS) OpenURL(ctx context.Context, url string) error {
	return exec.CommandContext(ctx, "open", url).Start()
}

func (darwinOS) RevealInFileManager(ctx context.Context, path string) error {
	return exec.CommandContext(ctx, "open", "-R", path).Start()
}

func (darwinOS) DetachProcess(ctx context.Context, spec ProcessSpec) error {
	return detach(ctx, spec)
}

func (darwinOS) GetText(ctx context.Context) (string, error) {
	return darwinClipboardGet(ctx)
}

func (darwinOS) SetText(ctx context.Context, text string) error {
	return darwinClipboardSet(ctx, text)
}

func (darwinOS) OpenFile(ctx context.Context, spec FileDialogSpec) (string, error) {
	return osascriptDialog(ctx, "file", spec)
}

func (darwinOS) OpenDir(ctx context.Context, spec FileDialogSpec) (string, error) {
	return osascriptDialog(ctx, "dir", spec)
}

func (darwinOS) SaveFile(ctx context.Context, spec FileDialogSpec) (string, error) {
	return osascriptDialog(ctx, "save", spec)
}

func (darwinOS) Notify(ctx context.Context, title, body string) error {
	return darwinNotify(ctx, title, body)
}

func (darwinOS) Hardware(ctx context.Context) (HardwareInfo, error) {
	return darwinHardware(ctx)
}

func (darwinOS) Memory(context.Context) (MemoryInfo, error) {
	return darwinMemory()
}

func (darwinOS) DiskFree(path string) (uint64, error) {
	if err := guardOS("darwin"); err != nil {
		return 0, err
	}
	return darwinDiskFree(path)
}

func (darwinOS) Proxy() (ProxyInfo, error) {
	return darwinProxy(context.Background())
}

func (darwinOS) LaunchEnv(ctx context.Context, pref GPUPref) ([]string, error) {
	return gpuLaunchEnv("darwin", ctx, pref)
}

func (darwinOS) Environment(ctx context.Context, pid int) ([]string, error) {
	return darwinEnvironment(ctx, pid)
}

func (darwinOS) LaunchScript(ctx context.Context, spec ScriptSpec) (string, error) {
	return launchScriptFor("darwin", spec)
}

func (darwinOS) Cleanup(ctx context.Context, name string) error {
	return cleanupProcess(ctx, "darwin", name)
}

func (darwinOS) StartDetachedProcess(ctx context.Context, spec ProcessSpec) (int, error) {
	if err := guardOS("darwin"); err != nil {
		return 0, err
	}
	return startDetachedProcess(spec)
}

func (darwinOS) StopProcess(ctx context.Context, pid int) error {
	if err := guardOS("darwin"); err != nil {
		return err
	}
	return stopDetachedProcess(ctx, pid)
}

func (darwinOS) Protect(plaintext []byte) ([]byte, error) {
	return darwinKeychainProtect(plaintext)
}

func (darwinOS) Unprotect(blob []byte) ([]byte, error) {
	return darwinKeychainUnprotect(blob)
}

func (darwinOS) Acquire(ctx context.Context, name string) (func() error, error) {
	if err := guardOS("darwin"); err != nil {
		return nil, err
	}
	dataDir, err := (darwinOS{}).DataDir()
	if err != nil {
		return nil, err
	}
	return acquireFileLock(ctx, dataDir, name)
}

func (darwinOS) CreateDesktop(ctx context.Context, spec ShortcutSpec) error {
	return darwinDesktopShortcut(ctx, spec)
}

func (darwinOS) MoveToTrash(ctx context.Context, path string) error {
	return darwinMoveToTrash(ctx, path)
}

func (darwinOS) ContainerPaths(ctx context.Context) ([]string, error) {
	return darwinContainerPaths(ctx)
}

func (darwinOS) SignatureInfo(ctx context.Context, path string) (SignatureInfo, error) {
	return darwinSignatureInfo(ctx, path)
}
