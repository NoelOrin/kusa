package instance

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestEndToEndInstanceLifecycle 用真实磁盘走完整生命周期。
func TestEndToEndInstanceLifecycle(t *testing.T) {
	root := t.TempDir()
	s := NewManager(root)

	// 创建
	if _, err := s.Create(context.Background(), Instance{Name: "survival", VersionID: "1.20.4", Isolated: true, MemoryMB: 4096}); err != nil {
		t.Fatal(err)
	}
	// 中文名应被拒绝（跨平台安全）
	if _, err := s.Create(context.Background(), Instance{Name: "中文名", VersionID: "1.20.4"}); err != nil {
		t.Fatalf("中文实例名应被允许: %v", err)
	}
	// 路径分隔符必须拒绝：否则会写出实例根目录之外
	if _, err := s.Create(context.Background(), Instance{Name: "a/b", VersionID: "1.20.4"}); err == nil {
		t.Fatal("含路径分隔符的实例名应被拒绝")
	}

	if _, err := s.Create(context.Background(), Instance{Name: "creative", VersionID: "1.21", Isolated: true}); err != nil {
		t.Fatal(err)
	}

	// 列表
	items, err := s.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("实例数 = %d, want 3: %+v", len(items), items)
	}

	// 更新
	got, err := s.Get(context.Background(), "creative")
	if err != nil {
		t.Fatal(err)
	}
	got.MemoryMB = 8192
	if err := s.Save(context.Background(), got); err != nil {
		t.Fatal(err)
	}
	reloaded, err := s.Get(context.Background(), "creative")
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.MemoryMB != 8192 {
		t.Fatalf("内存未持久化: %d", reloaded.MemoryMB)
	}

	// 重命名
	if _, err := s.Rename(context.Background(), "creative", "builder"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(context.Background(), "builder"); err != nil {
		t.Fatalf("重命名后应能读取: %v", err)
	}

	// 目录布局确实建好了
	layout := LayoutFor(root, filepath.Join(root, "versions", "builder"), true)
	if _, err := os.Stat(layout.ModsDir); err != nil {
		t.Fatalf("mods 目录未创建: %v", err)
	}

	// 删除
	if err := s.Delete(context.Background(), "builder"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "versions", "builder")); !os.IsNotExist(err) {
		t.Fatal("目录应被删除")
	}
}
