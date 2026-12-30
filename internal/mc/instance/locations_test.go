package instance

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newLocationTestManager(t *testing.T) (*Manager, string, string, string) {
	t.Helper()
	base := t.TempDir()
	defaultRoot := filepath.Join(base, "default")
	rootA := filepath.Join(base, "disks", "a")
	rootB := filepath.Join(base, "disks", "b")
	m := NewManager(defaultRoot, filepath.Join(base, "game"))
	return m, defaultRoot, rootA, rootB
}

func TestCreateAtScattersInstancesAcrossFolders(t *testing.T) {
	ctx := context.Background()
	m, defaultRoot, rootA, rootB := newLocationTestManager(t)
	if _, err := m.CreateAt(ctx, Instance{Name: "alpha", VersionID: "1.20.4", Isolated: true}, rootA); err != nil {
		t.Fatalf("CreateAt alpha: %v", err)
	}
	if _, err := m.CreateAt(ctx, Instance{Name: "beta", VersionID: "1.21.1", Isolated: true}, rootB); err != nil {
		t.Fatalf("CreateAt beta: %v", err)
	}
	if _, err := m.Create(ctx, Instance{Name: "gamma", VersionID: "1.20.1", Isolated: true}); err != nil {
		t.Fatalf("Create gamma: %v", err)
	}
	for name, want := range map[string]string{
		"alpha": filepath.Join(rootA, "alpha"),
		"beta":  filepath.Join(rootB, "beta"),
		"gamma": filepath.Join(defaultRoot, "gamma"),
	} {
		got, err := m.Dir(name)
		if err != nil || got != want {
			t.Errorf("Dir(%q) = %q, %v; want %q", name, got, err, want)
		}
		if _, err := os.Stat(filepath.Join(got, MetaFileName)); err != nil {
			t.Errorf("%s metadata missing: %v", name, err)
		}
	}
	roots, err := m.Roots()
	if err != nil || len(roots) != 3 || roots[0] != defaultRoot || roots[1] != rootA || roots[2] != rootB {
		t.Fatalf("Roots = %v err=%v", roots, err)
	}
	// 新 Manager 从登记文件恢复额外文件夹。
	reopened := NewManager(defaultRoot, filepath.Join(filepath.Dir(defaultRoot), "game"))
	if got, err := reopened.Dir("beta"); err != nil || got != filepath.Join(rootB, "beta") {
		t.Fatalf("reopened Dir(beta) = %q err=%v", got, err)
	}
	list, err := reopened.List(ctx)
	if err != nil || len(list) != 3 || list[0].Name != "alpha" || list[1].Name != "beta" || list[2].Name != "gamma" {
		t.Fatalf("List = %+v err=%v", list, err)
	}
}

func TestCreateAtRejectsDuplicateNamesAcrossFolders(t *testing.T) {
	ctx := context.Background()
	m, defaultRoot, rootA, rootB := newLocationTestManager(t)
	if _, err := m.CreateAt(ctx, Instance{Name: "same", VersionID: "1.20.4", Isolated: true}, rootA); err != nil {
		t.Fatal(err)
	}
	for _, location := range []string{rootB, defaultRoot, rootA, ""} {
		if _, err := m.CreateAt(ctx, Instance{Name: "same", VersionID: "1.20.4", Isolated: true}, location); !errors.Is(err, ErrDuplicate) {
			t.Errorf("CreateAt in %q with duplicate name err = %v, want ErrDuplicate", location, err)
		}
	}
	if _, err := os.Stat(filepath.Join(rootB, "same")); !os.IsNotExist(err) {
		t.Fatalf("duplicate creation should not create directory: %v", err)
	}
}

func TestCreateAtRejectsFolderThatIsAnInstance(t *testing.T) {
	ctx := context.Background()
	m, _, rootA, _ := newLocationTestManager(t)
	if _, err := m.CreateAt(ctx, Instance{Name: "alpha", VersionID: "1.20.4", Isolated: true}, rootA); err != nil {
		t.Fatal(err)
	}
	if _, err := m.CreateAt(ctx, Instance{Name: "nested", VersionID: "1.20.4", Isolated: true}, filepath.Join(rootA, "alpha")); err == nil {
		t.Fatal("creating inside an instance directory should fail")
	}
	roots, _ := m.Roots()
	for _, root := range roots {
		if root == filepath.Join(rootA, "alpha") {
			t.Fatalf("instance directory must not be registered as an instance root")
		}
	}
}

func TestMultiRootLifecycle(t *testing.T) {
	ctx := context.Background()
	m, defaultRoot, rootA, rootB := newLocationTestManager(t)
	if _, err := m.CreateAt(ctx, Instance{Name: "alpha", VersionID: "1.20.4", Isolated: true}, rootA); err != nil {
		t.Fatal(err)
	}
	if _, err := m.CreateAt(ctx, Instance{Name: "beta", VersionID: "1.20.4", Isolated: true}, rootB); err != nil {
		t.Fatal(err)
	}
	// Save 与 Layout 都指向真实目录。
	inst, err := m.Get(ctx, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	inst.MemoryMB = 4096
	inst.MemoryMode = "custom"
	if err := m.Save(ctx, inst); err != nil {
		t.Fatalf("Save: %v", err)
	}
	saved, _ := m.Get(ctx, "alpha")
	if saved.MemoryMB != 4096 || saved.MemoryMode != "custom" {
		t.Fatalf("saved instance = %+v", saved)
	}
	layout, err := m.Layout("alpha")
	if err != nil || layout.Root != filepath.Join(rootA, "alpha") || layout.ModsDir != filepath.Join(rootA, "alpha", "mods") {
		t.Fatalf("Layout = %+v err=%v", layout, err)
	}
	if _, err := os.Stat(layout.ModsDir); err != nil {
		t.Fatalf("layout mods dir: %v", err)
	}
	// 重命名保留在原来的文件夹，且仍按全局唯一名查找。
	renamed, err := m.Rename(ctx, "alpha", "alpha2")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if renamed.Name != "alpha2" {
		t.Fatalf("renamed = %+v", renamed)
	}
	if _, err := os.Stat(filepath.Join(rootA, "alpha2", MetaFileName)); err != nil {
		t.Fatalf("renamed metadata not in original folder: %v", err)
	}
	if _, err := m.Dir("alpha"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old name lookup err = %v", err)
	}
	if _, err := m.Rename(ctx, "alpha2", "beta"); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("rename to existing name err = %v", err)
	}
	// 复制从自定义文件夹到默认根。
	copied, err := m.Copy(ctx, "alpha2", "alpha-copy")
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if copied.Name != "alpha-copy" {
		t.Fatalf("copied = %+v", copied)
	}
	if got, _ := m.Dir("alpha-copy"); got != filepath.Join(defaultRoot, "alpha-copy") {
		t.Fatalf("copy dir = %q", got)
	}
	// 导出读取自定义目录内容。
	dest := filepath.Join(t.TempDir(), "alpha2.zip")
	if err := m.Export(ctx, "alpha2", dest, ExportOptions{IncludeConfigs: true}, nil); err != nil {
		t.Fatalf("Export: %v", err)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("exported zip missing: %v", err)
	}
	// 删除散落实例只删它自己的目录。
	if err := m.Delete(ctx, "beta"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootB, "beta")); !os.IsNotExist(err) {
		t.Fatalf("beta directory should be removed: %v", err)
	}
	if _, err := os.Stat(rootB); err != nil {
		t.Fatalf("root folder should remain: %v", err)
	}
	if _, err := m.Dir("beta"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted Dir err = %v", err)
	}
}

func TestAddRootIncludesExistingScatteredInstance(t *testing.T) {
	ctx := context.Background()
	m, defRoot, rootA, _ := newLocationTestManager(t)
	// 模拟用户在任意文件夹中已有的实例目录（含 instance.json）。
	manual := filepath.Join(rootA, "manual")
	if err := os.MkdirAll(manual, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := m.writeMeta(manual, Instance{Name: "manual", VersionID: "1.12.2", Isolated: true}); err != nil {
		t.Fatal(err)
	}
	list, err := m.List(ctx)
	if err != nil || len(list) != 0 {
		t.Fatalf("before AddRoot list = %+v err=%v", list, err)
	}
	if err := m.AddRoot(rootA); err != nil {
		t.Fatalf("AddRoot: %v", err)
	}
	list, err = m.List(ctx)
	if err != nil || len(list) != 1 || list[0].Name != "manual" {
		t.Fatalf("after AddRoot list = %+v err=%v", list, err)
	}
	if got, _ := m.Dir("manual"); got != manual {
		t.Fatalf("Dir(manual) = %q want %q", got, manual)
	}
	// 添加默认根与重复根是幂等的。
	rootsBefore, _ := m.Roots()
	if err := m.AddRoot(rootA); err != nil {
		t.Fatal(err)
	}
	if err := m.AddRoot(defRoot); err != nil {
		t.Fatal(err)
	}
	rootsAfter, _ := m.Roots()
	if len(rootsAfter) != len(rootsBefore) {
		t.Fatalf("AddRoot not idempotent: before=%v after=%v", rootsBefore, rootsAfter)
	}
	// 实例目录本身不能登记为根。
	if err := m.AddRoot(manual); err == nil {
		t.Fatal("adding an instance directory as a root should fail")
	}
}
