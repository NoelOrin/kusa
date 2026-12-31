package instance

import (
	"context"
	"encoding/json"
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
	return NewManager(filepath.Join(root, "game"))
}

func TestValidateExtendedFields(t *testing.T) {
	i := Instance{
		Name:          "survival",
		VersionID:     "1.20.4",
		GPUPreference: platform.GPUHighPerf,
		ExtraJVM:      []string{"-XX:+UseG1GC"},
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
	}
	if _, err := m.Create(context.Background(), spec); err != nil {
		t.Fatal(err)
	}
	got, err := m.Get(context.Background(), "meta")
	if err != nil {
		t.Fatal(err)
	}
	if got.VersionID != "meta" || got.MemoryMB != 4096 || got.GPUPreference != platform.GPUIntegrated {
		t.Fatalf("元数据往返不一致: %+v", got)
	}
	if len(got.ExtraJVM) != 1 || got.ExtraJVM[0] != "-Dfoo=bar" || len(got.ExtraGame) != 1 {
		t.Fatalf("追加参数未持久化: %+v", got)
	}
	if got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
		t.Fatalf("时间戳未规范化: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(m.VersionsRoot(), "meta", MetaFileName)); err != nil {
		t.Fatalf("instance.json 未写入: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(m.VersionsRoot(), "meta"))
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
	dir := filepath.Join(m.VersionsRoot(), "broken")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, MetaFileName), []byte("{oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte("{}"), 0o644); err != nil {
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
	if _, err := os.Stat(filepath.Join(m.VersionsRoot(), "old")); !os.IsNotExist(err) {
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
	toDir := filepath.Join(m.VersionsRoot(), "new")
	if err := os.MkdirAll(toDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Rename(context.Background(), "old", "new"); err == nil {
		t.Fatal("应因目标目录已存在而失败")
	}
	if _, err := os.Stat(filepath.Join(m.VersionsRoot(), "old", MetaFileName)); err != nil {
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
	if _, err := os.Stat(filepath.Join(m.VersionsRoot(), "gone")); !os.IsNotExist(err) {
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

func TestCreateMaterializesSelfContainedVersionDir(t *testing.T) {
	m := newManager(t)
	baseDir := filepath.Join(m.VersionsRoot(), "1.20.4")
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(baseDir, "1.20.4.json"), []byte(`{"id":"1.20.4","mainClass":"Main"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(baseDir, "1.20.4.jar"), []byte("jar-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := m.Create(context.Background(), Instance{Name: "我的生存", VersionID: "1.20.4", Isolated: true})
	if err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Join(m.GameRoot, "versions", "我的生存")
	if got.VersionID != "我的生存" {
		t.Fatalf("VersionID = %q, want 与实例名一致", got.VersionID)
	}
	raw, err := os.ReadFile(filepath.Join(wantDir, "我的生存.json"))
	if err != nil {
		t.Fatalf("实例目录缺少同名版本清单: %v", err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil || obj["id"] != "我的生存" || obj["mainClass"] != "Main" {
		t.Fatalf("清单内容不符合预期: %s (%v)", raw, err)
	}
	jar, err := os.ReadFile(filepath.Join(wantDir, "我的生存.jar"))
	if err != nil || string(jar) != "jar-bytes" {
		t.Fatalf("实例 jar 未落盘: %q %v", jar, err)
	}
	l, err := m.Layout("我的生存")
	if err != nil || l.GameDir != wantDir {
		t.Fatalf("隔离实例游戏目录应为版本目录自身: %+v %v", l, err)
	}
}

func TestExternalVersionFolderWithoutMetaIsInstance(t *testing.T) {
	m := newManager(t)
	dir := filepath.Join(m.VersionsRoot(), "external")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "external.json"), []byte(`{"id":"external"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	inst, err := m.Get(context.Background(), "external")
	if err != nil || inst.Name != "external" || inst.VersionID != "external" {
		t.Fatalf("外部版本目录应可直接作为实例读取: %+v %v", inst, err)
	}
	items, err := m.List(context.Background())
	if err != nil || len(items) != 1 || items[0].Name != "external" {
		t.Fatalf("外部版本目录应出现在列表中: %+v %v", items, err)
	}
}

func TestSavePersistsCategoryAndFavorite(t *testing.T) {
	m := newManager(t)
	if _, err := m.Create(context.Background(), Instance{Name: "one", VersionID: "1.20.4", Category: "生存", Favorite: true}); err != nil {
		t.Fatal(err)
	}
	got, err := m.Get(context.Background(), "one")
	if err != nil {
		t.Fatal(err)
	}
	if got.Category != "生存" || !got.Favorite {
		t.Fatalf("分类与收藏未持久化: %+v", got)
	}
	if err := m.UpdateCategory(context.Background(), "生存", "主玩"); err != nil {
		t.Fatal(err)
	}
	got, err = m.Get(context.Background(), "one")
	if err != nil {
		t.Fatal(err)
	}
	if got.Category != "主玩" || !got.Favorite {
		t.Fatalf("分类改名后归属未同步: %+v", got)
	}
}

func TestRenameSyncsVersionJSONJarAndID(t *testing.T) {
	m := newManager(t)
	dir := filepath.Join(m.VersionsRoot(), "oldname")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "oldname.json"), []byte(`{"id":"oldname","type":"release"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "oldname.jar"), []byte("jar"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Rename(context.Background(), "oldname", "newname"); err != nil {
		t.Fatal(err)
	}
	newDir := filepath.Join(m.VersionsRoot(), "newname")
	raw, err := os.ReadFile(filepath.Join(newDir, "newname.json"))
	if err != nil {
		t.Fatalf("重命名后应存在 <新名>.json: %v", err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil || obj["id"] != "newname" || obj["type"] != "release" {
		t.Fatalf("重命名后 JSON id 未同步且字段丢失: %s", raw)
	}
	if _, err := os.Stat(filepath.Join(newDir, "newname.jar")); err != nil {
		t.Fatalf("重命名后应存在 <新名>.jar: %v", err)
	}
	if _, err := os.Stat(filepath.Join(newDir, "oldname.json")); !os.IsNotExist(err) {
		t.Fatal("旧 json 不应残留")
	}
}

func TestRenameCaseOnlyPreservesManifest(t *testing.T) {
	m := newManager(t)
	if _, err := m.Create(context.Background(), Instance{Name: "demo", VersionID: "1.20.4"}); err != nil {
		t.Fatal(err)
	}
	// 仅在大小写不敏感文件系统（如默认 macOS APFS）上有意义。
	lower := filepath.Join(m.VersionsRoot(), "demo", "demo.json")
	upper := filepath.Join(m.VersionsRoot(), "demo", "DEMO.json")
	if !sameFile(lower, upper) {
		t.Skip("文件系统区分大小写，跳过大小写重命名用例")
	}
	if _, err := m.Rename(context.Background(), "demo", "DEMO"); err != nil {
		t.Fatal(err)
	}
	jsonPath := filepath.Join(m.VersionsRoot(), "DEMO", "DEMO.json")
	raw, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("大小写重命名后版本清单应存在: %v", err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil || obj["id"] != "DEMO" {
		t.Fatalf("版本清单 id 未同步: %s", raw)
	}
	if _, err := m.Get(context.Background(), "DEMO"); err != nil {
		t.Fatalf("大小写重命名后应能读取实例: %v", err)
	}
}
