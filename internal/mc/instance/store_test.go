package instance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newStore(t *testing.T) Store {
	t.Helper()
	return Store{Root: t.TempDir()}
}

func TestStoreCreateBuildsLayout(t *testing.T) {
	s := newStore(t)
	inst := Instance{Name: "survival", VersionID: "1.20.4", Isolated: true, MemoryMB: 4096}

	if err := s.Create(inst); err != nil {
		t.Fatal(err)
	}

	layout := LayoutFor(filepath.Join(s.Root, "survival"), inst)
	for _, dir := range []string{layout.GameDir, layout.ModsDir, layout.SavesDir} {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			t.Fatalf("目录 %s 未创建: %v", dir, err)
		}
	}
	if _, err := os.Stat(filepath.Join(s.Root, "survival", MetaFileName)); err != nil {
		t.Fatalf("配置文件未写入: %v", err)
	}
}

func TestStoreCreateRejectsDuplicate(t *testing.T) {
	s := newStore(t)
	inst := Instance{Name: "dup", VersionID: "1.20.4"}

	if err := s.Create(inst); err != nil {
		t.Fatal(err)
	}
	// 覆盖会静默毁掉用户存档，必须拒绝。
	if err := s.Create(inst); err == nil {
		t.Fatal("重名创建应被拒绝")
	}
}

func TestStoreCreateRejectsInvalidName(t *testing.T) {
	s := newStore(t)
	if err := s.Create(Instance{Name: "bad/name", VersionID: "1.20.4"}); err == nil {
		t.Fatal("非法名应被拒绝")
	}
}

func TestStoreListRoundTrip(t *testing.T) {
	s := newStore(t)
	for _, name := range []string{"beta", "alpha"} {
		if err := s.Create(Instance{Name: name, VersionID: "1.20.4", MemoryMB: 2048}); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("实例数 = %d", len(got))
	}
	if got[0].Name != "alpha" || got[1].Name != "beta" {
		t.Fatalf("未按名排序: %+v", got)
	}
}

func TestStoreListIncludesBareDirs(t *testing.T) {
	s := newStore(t)
	// 用户手动放进来的游戏目录没有 instance.json，也该可见。
	if err := os.MkdirAll(filepath.Join(s.Root, "manual"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "manual" {
		t.Fatalf("手动目录应被列出: %+v", got)
	}
}

// TestStoreListExcludesSharedDirs 保证非隔离实例的共享目录不被当成实例。
func TestStoreListExcludesSharedDirs(t *testing.T) {
	s := newStore(t)
	for name := range sharedDirNames {
		if err := os.MkdirAll(filepath.Join(s.Root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Create(Instance{Name: "real", VersionID: "1.20.4"}); err != nil {
		t.Fatal(err)
	}

	got, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "real" {
		t.Fatalf("共享目录不应被列为实例: %+v", got)
	}
}

func TestStoreListEmptyWhenRootMissing(t *testing.T) {
	s := Store{Root: filepath.Join(t.TempDir(), "nope")}
	got, err := s.List()
	if err != nil {
		t.Fatalf("根目录不存在不应报错: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("应为空: %+v", got)
	}
}

func TestStoreGetReportsMissing(t *testing.T) {
	s := newStore(t)
	if _, err := s.Get("nope"); err == nil {
		t.Fatal("不存在的实例应报错")
	}
}

func TestStoreSaveUpdatesConfig(t *testing.T) {
	s := newStore(t)
	if err := s.Create(Instance{Name: "x", VersionID: "1.20.4", MemoryMB: 2048}); err != nil {
		t.Fatal(err)
	}

	updated := Instance{Name: "x", VersionID: "1.21", MemoryMB: 8192}
	if err := s.Save(updated); err != nil {
		t.Fatal(err)
	}

	got, err := s.Get("x")
	if err != nil {
		t.Fatal(err)
	}
	if got.MemoryMB != 8192 || got.VersionID != "1.21" {
		t.Fatalf("配置未更新: %+v", got)
	}
}

func TestStoreSaveRejectsMissing(t *testing.T) {
	s := newStore(t)
	if err := s.Save(Instance{Name: "ghost", VersionID: "1.20.4"}); err == nil {
		t.Fatal("保存不存在的实例应报错")
	}
}

func TestStoreRenameMovesDir(t *testing.T) {
	s := newStore(t)
	if err := s.Create(Instance{Name: "old", VersionID: "1.20.4"}); err != nil {
		t.Fatal(err)
	}

	if err := s.Rename("old", "new"); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(s.Root, "old")); !os.IsNotExist(err) {
		t.Fatal("旧目录应消失")
	}
	got, err := s.Get("new")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "new" {
		t.Fatalf("Name = %q", got.Name)
	}
}

func TestStoreRenameRejectsOccupied(t *testing.T) {
	s := newStore(t)
	if err := s.Create(Instance{Name: "a", VersionID: "1.20.4"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Create(Instance{Name: "b", VersionID: "1.20.4"}); err != nil {
		t.Fatal(err)
	}

	if err := s.Rename("a", "b"); err == nil {
		t.Fatal("目标名被占用应报错")
	}
}

func TestStoreDeleteRemovesTree(t *testing.T) {
	s := newStore(t)
	if err := s.Create(Instance{Name: "gone", VersionID: "1.20.4"}); err != nil {
		t.Fatal(err)
	}

	if err := s.Delete("gone"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.Root, "gone")); !os.IsNotExist(err) {
		t.Fatal("目录应被删除")
	}
}

func TestStoreDeleteReportsMissing(t *testing.T) {
	s := newStore(t)
	if err := s.Delete("never"); err == nil {
		t.Fatal("删除不存在的实例应报错")
	}
}

func TestStoreListCollectsBrokenConfig(t *testing.T) {
	s := newStore(t)
	if err := s.Create(Instance{Name: "good", VersionID: "1.20.4"}); err != nil {
		t.Fatal(err)
	}

	badDir := filepath.Join(s.Root, "broken")
	if err := os.MkdirAll(badDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, MetaFileName), []byte("{ not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := s.List()
	if err == nil {
		t.Fatal("坏配置应被报告")
	}
	if len(got) != 1 || got[0].Name != "good" {
		t.Fatalf("好实例不应因坏配置丢失: %+v", got)
	}
	if !strings.Contains(err.Error(), "broken") {
		t.Fatalf("错误应指出坏实例: %v", err)
	}
}

func TestStorePreservesLaunchOverrides(t *testing.T) {
	s := newStore(t)
	fullscreen := true
	inst := Instance{
		Name: "launch", VersionID: "1.20.4", Isolated: true,
		MemoryMB: 4096, ExtraJVM: []string{"-XX:+UseG1GC"}, ExtraGame: []string{"--demo"},
		WindowWidth: 1280, WindowHeight: 720, Fullscreen: &fullscreen, AutoJoinServer: "mc.example.com:25566",
	}
	if err := s.Create(inst); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get("launch")
	if err != nil {
		t.Fatal(err)
	}
	if got.WindowWidth != 1280 || got.WindowHeight != 720 || got.Fullscreen == nil || !*got.Fullscreen {
		t.Fatalf("窗口/全屏覆盖未持久化: %+v", got)
	}
	if len(got.ExtraJVM) != 1 || len(got.ExtraGame) != 1 || got.MemoryMB != 4096 {
		t.Fatalf("启动参数覆盖未持久化: %+v", got)
	}
	if got.AutoJoinServer != "mc.example.com:25566" {
		t.Fatalf("自动进入服务器未持久化: %+v", got)
	}
}
