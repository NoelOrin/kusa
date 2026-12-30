package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/NoelOrin/kusa/internal/platform"
)

func (f *fakeOS) MoveToTrash(_ context.Context, path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.trashed = append(f.trashed, path)
	if f.trashErr != nil {
		return f.trashErr
	}
	return os.RemoveAll(path)
}

func TestTrashInstanceSaveMod(t *testing.T) {
	a, fake := newTestApp(t)
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := a.cmdCreateInstance(ctx, "inst", "1.20.4"); err != nil {
		t.Fatalf("cmdCreateInstance: %v", err)
	}
	instDir := filepath.Join(a.InstancesDir, "inst")
	modsDir := filepath.Join(instDir, "mods")
	saveDir := filepath.Join(instDir, "saves", "World")
	if err := os.MkdirAll(modsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(saveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modsDir, "example.jar"), []byte("jar"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(saveDir, "level.dat"), []byte("level"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := a.cmdTrashMod(ctx, "inst", "example.jar"); err != nil {
		t.Fatalf("cmdTrashMod: %v", err)
	}
	if _, err := os.Stat(filepath.Join(modsDir, "example.jar")); !os.IsNotExist(err) {
		t.Fatal("mod 应已被移走")
	}
	if err := a.cmdTrashSave(ctx, "inst", "World"); err != nil {
		t.Fatalf("cmdTrashSave: %v", err)
	}
	if _, err := os.Stat(saveDir); !os.IsNotExist(err) {
		t.Fatal("存档应已被移走")
	}
	if err := a.cmdTrashInstance(ctx, "inst"); err != nil {
		t.Fatalf("cmdTrashInstance: %v", err)
	}
	if _, err := os.Stat(instDir); !os.IsNotExist(err) {
		t.Fatal("实例应已被移走")
	}
	if len(a.UI.Instances) != 0 {
		t.Fatalf("移走实例后快照未刷新: %+v", a.UI.Instances)
	}
	if len(fake.trashed) != 3 {
		t.Fatalf("MoveToTrash 调用次数 = %d (%v)", len(fake.trashed), fake.trashed)
	}
	if fake.trashed[2] != instDir {
		t.Fatalf("实例回收站路径 = %q, want %q", fake.trashed[2], instDir)
	}
}

func TestTrashUnsupportedPropagatesAndKeepsFiles(t *testing.T) {
	a, fake := newTestApp(t)
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := a.cmdCreateInstance(ctx, "inst", "1.20.4"); err != nil {
		t.Fatalf("cmdCreateInstance: %v", err)
	}
	saveDir := filepath.Join(a.InstancesDir, "inst", "saves", "World")
	if err := os.MkdirAll(saveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fake.trashErr = platform.ErrUnsupported
	err := a.cmdTrashSave(ctx, "inst", "World")
	if !errors.Is(err, platform.ErrUnsupported) {
		t.Fatalf("不支持回收站时应透出 ErrUnsupported: %v", err)
	}
	if _, statErr := os.Stat(saveDir); statErr != nil {
		t.Fatalf("回收站失败时不应删除存档: %v", statErr)
	}
	if err := a.cmdTrashSave(ctx, "inst", "../escape"); err == nil {
		t.Fatal("越界存档 id 应报错")
	}
	if err := a.cmdTrashMod(ctx, "inst", "../escape.jar"); err == nil {
		t.Fatal("越界 mod 文件名应报错")
	}
}
