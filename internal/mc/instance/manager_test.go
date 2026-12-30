package instance

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/platform"
)

func newManager(t *testing.T) *Manager {
	t.Helper()
	root := t.TempDir()
	return NewManager(filepath.Join(root, "instances"), filepath.Join(root, "game"))
}

func TestValidateExtendedFields(t *testing.T) {
	i := Instance{
		Name:          "survival",
		VersionID:     "1.20.4",
		GPUPreference: platform.GPUHighPerf,
		ExtraJVM:      []string{"-XX:+UseG1GC"},
		Icon:          "icon.png",
	}
	if err := i.Validate(); err != nil {
		t.Fatal(err)
	}
	if i.GPUPreference != platform.GPUHighPerf {
		t.Fatalf("GPUPreference = %q", i.GPUPreference)
	}
	for _, pref := range []platform.GPUPref{platform.GPUAuto, platform.GPUHighPerf, platform.GPUIntegrated} {
		i.GPUPreference = pref
		if err := i.Validate(); err != nil {
			t.Fatalf("GPU 偏好 %q 应合法: %v", pref, err)
		}
	}
	i.GPUPreference = "bogus"
	if err := i.Validate(); err == nil {
		t.Fatal("非法 GPU 偏好应被拒绝")
	}
}

func TestMetaAtomicWriteReload(t *testing.T) {
	m := newManager(t)
	spec := Instance{
		Name:          "meta",
		VersionID:     "1.21",
		Isolated:      true,
		MemoryMB:      4096,
		GPUPreference: platform.GPUIntegrated,
		ExtraJVM:      []string{"-Dfoo=bar"},
		ExtraGame:     []string{"--demo"},
		Icon:          "icon.png",
	}
	if _, err := m.Create(context.Background(), spec); err != nil {
		t.Fatal(err)
	}
	got, err := m.Get(context.Background(), "meta")
	if err != nil {
		t.Fatal(err)
	}
	if got.VersionID != "1.21" || got.MemoryMB != 4096 || got.GPUPreference != platform.GPUIntegrated {
		t.Fatalf("元数据往返不一致: %+v", got)
	}
	if len(got.ExtraJVM) != 1 || got.ExtraJVM[0] != "-Dfoo=bar" || len(got.ExtraGame) != 1 {
		t.Fatalf("追加参数未持久化: %+v", got)
	}
	if got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
		t.Fatalf("时间戳未规范化: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(m.InstancesRoot, "meta", MetaFileName)); err != nil {
		t.Fatalf("instance.json 未写入: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(m.InstancesRoot, "meta"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == MetaFileName+".tmp" || filepath.Ext(e.Name()) == ".tmp" {
			t.Fatalf("临时文件残留: %s", e.Name())
		}
	}
}

func TestMetaCorruptJSONReturnsErrCorruptMetadata(t *testing.T) {
	m := newManager(t)
	dir := filepath.Join(m.InstancesRoot, "broken")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, MetaFileName), []byte("{oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Get(context.Background(), "broken"); !errors.Is(err, ErrCorruptMetadata) {
		t.Fatalf("err = %v, want ErrCorruptMetadata", err)
	}
}

func TestGetMissingReturnsErrNotFound(t *testing.T) {
	m := newManager(t)
	if _, err := m.Get(context.Background(), "ghost"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestCreateEnsuresLayoutAndMeta(t *testing.T) {
	m := newManager(t)
	got, err := m.Create(context.Background(), Instance{Name: "survival", VersionID: "1.20.4", Isolated: true, MemoryMB: 2048})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "survival" {
		t.Fatalf("Name = %q", got.Name)
	}
	l, err := m.Layout("survival")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{l.GameDir, l.ModsDir, l.SavesDir} {
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			t.Fatalf("目录 %s 未创建: %v", dir, err)
		}
	}
}

func TestCreateDuplicate(t *testing.T) {
	m := newManager(t)
	spec := Instance{Name: "dup", VersionID: "1.20.4"}
	if _, err := m.Create(context.Background(), spec); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Create(context.Background(), spec); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("err = %v, want ErrDuplicate", err)
	}
}

func TestSaveUpdatesTimestampAndFields(t *testing.T) {
	m := newManager(t)
	created, err := m.Create(context.Background(), Instance{Name: "x", VersionID: "1.20.4", MemoryMB: 2048})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	updated := created
	updated.MemoryMB = 8192
	updated.GPUPreference = platform.GPUHighPerf
	if err := m.Save(context.Background(), updated); err != nil {
		t.Fatal(err)
	}
	got, err := m.Get(context.Background(), "x")
	if err != nil {
		t.Fatal(err)
	}
	if got.MemoryMB != 8192 || got.GPUPreference != platform.GPUHighPerf {
		t.Fatalf("更新未落盘: %+v", got)
	}
	if !got.CreatedAt.Equal(created.CreatedAt) || !got.UpdatedAt.After(created.UpdatedAt) {
		t.Fatalf("时间戳异常: created=%v updated=%v", got.CreatedAt, got.UpdatedAt)
	}
}

func TestRenameMovesDirAndUpdatesName(t *testing.T) {
	m := newManager(t)
	if _, err := m.Create(context.Background(), Instance{Name: "old", VersionID: "1.20.4"}); err != nil {
		t.Fatal(err)
	}
	got, err := m.Rename(context.Background(), "old", "new")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "new" {
		t.Fatalf("Name = %q", got.Name)
	}
	if _, err := os.Stat(filepath.Join(m.InstancesRoot, "old")); !os.IsNotExist(err) {
		t.Fatal("旧目录应消失")
	}
	reloaded, err := m.Get(context.Background(), "new")
	if err != nil || reloaded.Name != "new" {
		t.Fatalf("重命名后读取失败: %+v %v", reloaded, err)
	}
}

func TestRenameRollsBackOnWriteFailure(t *testing.T) {
	m := newManager(t)
	if _, err := m.Create(context.Background(), Instance{Name: "old", VersionID: "1.20.4"}); err != nil {
		t.Fatal(err)
	}
	// 目标目录存在但没有 instance.json：目录重命名成功、元数据写入失败，必须回滚。
	toDir := filepath.Join(m.InstancesRoot, "new")
	if err := os.MkdirAll(toDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Rename(context.Background(), "old", "new"); err == nil {
		t.Fatal("应因目标目录已存在而失败")
	}
	if _, err := os.Stat(filepath.Join(m.InstancesRoot, "old", MetaFileName)); err != nil {
		t.Fatalf("回滚后旧实例应完好: %v", err)
	}
}

func TestDeleteKeepsGameRoot(t *testing.T) {
	m := newManager(t)
	if _, err := m.Create(context.Background(), Instance{Name: "gone", VersionID: "1.20.4"}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(m.GameRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(m.GameRoot, "keep.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.Delete(context.Background(), "gone"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(m.InstancesRoot, "gone")); !os.IsNotExist(err) {
		t.Fatal("实例目录应被删除")
	}
	if _, err := os.Stat(filepath.Join(m.GameRoot, "keep.txt")); err != nil {
		t.Fatalf("共享 game 目录不应被触碰: %v", err)
	}
}

func TestDeleteMissingReturnsErrNotFound(t *testing.T) {
	m := newManager(t)
	if err := m.Delete(context.Background(), "ghost"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}
