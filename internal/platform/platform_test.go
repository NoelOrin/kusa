package platform

import (
	"context"
	"errors"
	"runtime"
	"testing"
)

func TestCurrentMatchesGOOS(t *testing.T) {
	current := Current()
	if current == nil {
		t.Fatal("Current() 返回 nil")
	}
	if current.Name() != runtime.GOOS {
		t.Fatalf("Name() = %q, want %q", current.Name(), runtime.GOOS)
	}
}

func TestUnsupportedReportsErrUnsupported(t *testing.T) {
	os := unsupportedOS{name: "plan9"}
	ctx := context.Background()

	if os.Name() != "plan9" {
		t.Fatalf("Name() = %q, want plan9", os.Name())
	}
	if _, err := os.DataDir(); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("DataDir() err = %v, want ErrUnsupported", err)
	}
	if err := os.OpenURL(ctx, "https://example.com"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("OpenURL() err = %v, want ErrUnsupported", err)
	}
	if err := os.RevealInFileManager(ctx, "/tmp"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("RevealInFileManager() err = %v, want ErrUnsupported", err)
	}
	if err := os.DetachProcess(ctx, ProcessSpec{Path: "/bin/true"}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("DetachProcess() err = %v, want ErrUnsupported", err)
	}
	assertAllCapabilitiesUnsupported(t, os)
}

// assertAllCapabilitiesUnsupported 遍历能力接口，逐项断言返回 ErrUnsupported。
func assertAllCapabilitiesUnsupported(t *testing.T, os OS) {
	t.Helper()
	ctx := context.Background()
	if _, err := os.GetText(ctx); !errors.Is(err, ErrUnsupported) {
		t.Errorf("GetText() err = %v, want ErrUnsupported", err)
	}
	if err := os.SetText(ctx, "x"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("SetText() err = %v, want ErrUnsupported", err)
	}
	dialog := FileDialogSpec{Title: "t"}
	if _, err := os.OpenFile(ctx, dialog); !errors.Is(err, ErrUnsupported) {
		t.Errorf("OpenFile() err = %v, want ErrUnsupported", err)
	}
	if _, err := os.OpenDir(ctx, dialog); !errors.Is(err, ErrUnsupported) {
		t.Errorf("OpenDir() err = %v, want ErrUnsupported", err)
	}
	if _, err := os.SaveFile(ctx, dialog); !errors.Is(err, ErrUnsupported) {
		t.Errorf("SaveFile() err = %v, want ErrUnsupported", err)
	}
	if err := os.Notify(ctx, "t", "b"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Notify() err = %v, want ErrUnsupported", err)
	}
	if _, err := os.Hardware(ctx); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Hardware() err = %v, want ErrUnsupported", err)
	}
	if _, err := os.Memory(ctx); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Memory() err = %v, want ErrUnsupported", err)
	}
	if _, err := os.DiskFree("/tmp"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("DiskFree() err = %v, want ErrUnsupported", err)
	}
	if _, err := os.Proxy(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Proxy() err = %v, want ErrUnsupported", err)
	}
	if _, err := os.LaunchEnv(ctx, GPUAuto); !errors.Is(err, ErrUnsupported) {
		t.Errorf("LaunchEnv() err = %v, want ErrUnsupported", err)
	}
	if _, err := os.Environment(ctx, 1); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Environment() err = %v, want ErrUnsupported", err)
	}
	if _, err := os.LaunchScript(ctx, ScriptSpec{Target: "/bin/true"}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("LaunchScript() err = %v, want ErrUnsupported", err)
	}
	if err := os.Cleanup(ctx, "nonexistent"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Cleanup() err = %v, want ErrUnsupported", err)
	}
	if _, err := os.Protect([]byte("x")); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Protect() err = %v, want ErrUnsupported", err)
	}
	if _, err := os.Unprotect([]byte("x")); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Unprotect() err = %v, want ErrUnsupported", err)
	}
	if _, err := os.Acquire(ctx, "test"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Acquire() err = %v, want ErrUnsupported", err)
	}
	if err := os.CreateDesktop(ctx, ShortcutSpec{Name: "n", Target: "/bin/true"}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("CreateDesktop() err = %v, want ErrUnsupported", err)
	}
	if err := os.MoveToTrash(ctx, "/tmp/x"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("MoveToTrash() err = %v, want ErrUnsupported", err)
	}
	if _, err := os.ReadJavaInstalls(ctx); !errors.Is(err, ErrUnsupported) {
		t.Errorf("ReadJavaInstalls() err = %v, want ErrUnsupported", err)
	}
	if err := os.NotifyToast(ctx, "t", "b"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("NotifyToast() err = %v, want ErrUnsupported", err)
	}
	if _, err := os.ContainerPaths(ctx); !errors.Is(err, ErrUnsupported) {
		t.Errorf("ContainerPaths() err = %v, want ErrUnsupported", err)
	}
	if _, err := os.SignatureInfo(ctx, "/bin/true"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("SignatureInfo() err = %v, want ErrUnsupported", err)
	}
}

func TestDetachRequiresPath(t *testing.T) {
	if err := detach(context.Background(), ProcessSpec{}); err == nil {
		t.Fatal("缺少 Path 时应报错")
	}
}
