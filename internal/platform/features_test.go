package platform

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPlatformSpecificCapabilities(t *testing.T) {
	ctx := context.Background()
	switch runtime.GOOS {
	case "windows":
		if _, err := (windowsOS{}).ContainerPaths(ctx); !errors.Is(err, ErrUnsupported) {
			t.Errorf("Windows ContainerPaths() err = %v, want ErrUnsupported", err)
		}
		if _, err := (windowsOS{}).SignatureInfo(ctx, "C:\\Windows\\notepad.exe"); !errors.Is(err, ErrUnsupported) {
			t.Errorf("Windows SignatureInfo() err = %v, want ErrUnsupported", err)
		}
	case "darwin":
		assertAllCapabilitiesUnsupported(t, windowsOS{})
		if _, err := (darwinOS{}).ReadJavaInstalls(ctx); !errors.Is(err, ErrUnsupported) {
			t.Errorf("macOS ReadJavaInstalls() err = %v, want ErrUnsupported", err)
		}
		if err := (darwinOS{}).NotifyToast(ctx, "t", "b"); !errors.Is(err, ErrUnsupported) {
			t.Errorf("macOS NotifyToast() err = %v, want ErrUnsupported", err)
		}
	}
}

func TestGPUPreferenceLaunchEnv(t *testing.T) {
	ctx := context.Background()
	if _, err := Current().LaunchEnv(ctx, GPUPref("unknown")); err == nil {
		t.Fatal("未知偏好应报错")
	}
	env, err := Current().LaunchEnv(ctx, GPUAuto)
	if err != nil {
		t.Fatalf("GPUAuto LaunchEnv() err = %v", err)
	}
	if len(env) != 0 {
		t.Fatalf("GPUAuto 不应追加环境变量: %v", env)
	}
	for _, pref := range []GPUPref{GPUHighPerf, GPUIntegrated} {
		env, err := Current().LaunchEnv(ctx, pref)
		if err != nil {
			if errors.Is(err, ErrUnsupported) {
				continue
			}
			t.Fatalf("LaunchEnv(%s) err = %v", pref, err)
		}
		want := "KUSA_GPU_PREFERENCE=" + string(pref)
		found := false
		for _, entry := range env {
			if entry == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("LaunchEnv(%s) = %v, 缺少 %s", pref, env, want)
		}
	}
}

func TestDarwinContainerPaths(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("仅 macOS")
	}
	paths, err := (darwinOS{}).ContainerPaths(context.Background())
	if err != nil {
		t.Fatalf("ContainerPaths() err = %v", err)
	}
	if len(paths) == 0 {
		t.Fatal("ContainerPaths() 不应为空")
	}
}

func TestDarwinSignatureInfo(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("仅 macOS")
	}
	info, err := (darwinOS{}).SignatureInfo(context.Background(), "/usr/bin/true")
	if err != nil {
		t.Fatalf("SignatureInfo() err = %v", err)
	}
	if !info.Valid || info.Authority == "" {
		// 未签名或未联网校验时 Valid 可能为 false，但调用本身必须成功返回。
		t.Logf("系统二进制签名信息: %+v", info)
	}
}

func TestClipboardRoundTrip(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("仅 Windows/macOS")
	}
	ctx := context.Background()
	text := "kusa-clipboard-中文-123"
	if err := Current().SetText(ctx, text); err != nil {
		t.Skipf("当前环境无剪贴板服务: %v", err)
	}
	got, err := Current().GetText(ctx)
	if err != nil {
		t.Fatalf("GetText() err = %v", err)
	}
	if got != text {
		t.Fatalf("GetText() = %q, want %q", got, text)
	}
}

func TestMoveToTrash(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("仅 Windows/macOS")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "trash-me.txt")
	if err := os.WriteFile(file, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Current().MoveToTrash(context.Background(), file); err != nil {
		t.Skipf("当前环境无废纸篓服务: %v", err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("移入废纸篓后文件应不存在: %v", err)
	}
	// 清理测试产生的废纸篓条目由系统管理，不额外删除用户废纸篓内容。
}
