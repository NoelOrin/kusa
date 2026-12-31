package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateV1ExposesLegacyInstanceMeta(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state.db")
	legacy := `{"schemaVersion":1,"nextID":3,"categories":[{"id":1,"name":"生存"}],"instanceCategories":{"one":1},"favorites":[{"kind":"instance","projectID":"one","addedAt":1},{"kind":"mod","projectID":"p","addedAt":2}]}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cats, favs := s.TakeLegacyInstanceMeta()
	if cats["one"] != "生存" {
		t.Fatalf("实例分类未迁移: %+v", cats)
	}
	if len(favs) != 1 || favs[0].ProjectID != "one" {
		t.Fatalf("实例收藏未迁移: %+v", favs)
	}
	if rest, err := s.Favorites(ctx, ""); err != nil || len(rest) != 1 || rest[0].Kind != "mod" {
		t.Fatalf("非实例收藏不应丢失或保留实例收藏: %+v %v", rest, err)
	}
	if c2, f2 := s.TakeLegacyInstanceMeta(); len(c2) != 0 || len(f2) != 0 {
		t.Fatalf("legacy 数据应只交付一次: %+v %+v", c2, f2)
	}
}

func TestOpenMigrateIdempotent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open() 出错: %v", err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("首次 Migrate() 出错: %v", err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("重复 Migrate() 出错: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close() 出错: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("state.db 未创建: %v", err)
	}
}

func TestCategoriesAndInstanceCategory(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	a, err := s.AddCategory(ctx, "已完成", "#22c55e")
	if err != nil {
		t.Fatalf("AddCategory() 出错: %v", err)
	}
	if a.ID == 0 || a.Name != "已完成" || a.Color != "#22c55e" {
		t.Fatalf("Category = %+v", a)
	}
	b, err := s.AddCategory(ctx, "游玩中", "#3b82f6")
	if err != nil {
		t.Fatal(err)
	}
	if b.ID == a.ID {
		t.Fatal("分类 ID 应唯一")
	}
	if _, err := s.AddCategory(ctx, "已完成", "#000000"); err == nil {
		t.Fatal("重复分类名应被拒绝")
	}
	cats, err := s.Categories(ctx)
	if err != nil || len(cats) != 2 {
		t.Fatalf("Categories() = %v, %v", cats, err)
	}

	if err := s.RenameCategory(ctx, "游玩中", "主玩"); err != nil {
		t.Fatalf("RenameCategory() 出错: %v", err)
	}
	if err := s.RenameCategory(ctx, "主玩", "已完成"); err == nil {
		t.Fatal("重命名为已存在分类名应报错")
	}
	if err := s.DeleteCategory(ctx, "主玩"); err != nil {
		t.Fatalf("DeleteCategory() 出错: %v", err)
	}
	if err := s.DeleteCategory(ctx, "不存在"); err == nil {
		t.Fatal("删除不存在的分类应报错")
	}
}

func TestFavoritesToggle(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	on, err := s.ToggleFavorite(ctx, "mod", "sodium")
	if err != nil || !on {
		t.Fatalf("ToggleFavorite() = %v, %v", on, err)
	}
	if _, err := s.ToggleFavorite(ctx, "world", "survival"); err != nil {
		t.Fatal(err)
	}
	all, err := s.Favorites(ctx, "")
	if err != nil || len(all) != 2 {
		t.Fatalf("Favorites(%q) = %+v, %v", "", all, err)
	}
	mods, err := s.Favorites(ctx, "mod")
	if err != nil || len(mods) != 1 || mods[0].ProjectID != "sodium" || mods[0].AddedAt == 0 {
		t.Fatalf("Favorites(mod) = %+v, %v", mods, err)
	}
	on, err = s.ToggleFavorite(ctx, "mod", "sodium")
	if err != nil || on {
		t.Fatalf("取消收藏 = %v, %v", on, err)
	}
	mods, err = s.Favorites(ctx, "mod")
	if err != nil || len(mods) != 0 {
		t.Fatalf("取消收藏后 = %+v, %v", mods, err)
	}
}

func TestServersCRUD(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.SaveServer(ctx, ServerRecord{Name: "朋友服", Addr: "mc.example.com", Port: 25565, LastLatencyMS: 42}); err != nil {
		t.Fatalf("SaveServer() 出错: %v", err)
	}
	list, err := s.ListServers(ctx)
	if err != nil || len(list) != 1 || list[0].ID == 0 || list[0].Port != 25565 {
		t.Fatalf("ListServers() = %+v, %v", list, err)
	}
	id := list[0].ID
	if err := s.SaveServer(ctx, ServerRecord{ID: id, Name: "朋友服", Addr: "mc.example.com", Port: 25566, LastLatencyMS: 18}); err != nil {
		t.Fatalf("更新服务器出错: %v", err)
	}
	list, err = s.ListServers(ctx)
	if err != nil || len(list) != 1 || list[0].Port != 25566 || list[0].LastLatencyMS != 18 {
		t.Fatalf("更新后 = %+v, %v", list, err)
	}
	if err := s.SaveServer(ctx, ServerRecord{ID: 999, Name: "不存在", Addr: "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("未知 ID 应返回 ErrNotFound, got %v", err)
	}
	if err := s.DeleteServer(ctx, id); err != nil {
		t.Fatalf("DeleteServer() 出错: %v", err)
	}
	if err := s.DeleteServer(ctx, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("重复删除应返回 ErrNotFound, got %v", err)
	}
}

func TestAccountsCRUD(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.SaveAccount(ctx, AccountRecord{UUID: "offline-1", Name: "Steve", Type: "offline"}); err != nil {
		t.Fatalf("SaveAccount() 出错: %v", err)
	}
	accounts, err := s.ListAccounts(ctx)
	if err != nil || len(accounts) != 1 || accounts[0].ID == 0 || accounts[0].Name != "Steve" {
		t.Fatalf("ListAccounts() = %+v, %v", accounts, err)
	}
	id := accounts[0].ID
	if err := s.SaveAccount(ctx, AccountRecord{ID: id, UUID: "offline-1", Name: "Alex", Type: "offline", LastUsed: 123}); err != nil {
		t.Fatal(err)
	}
	accounts, err = s.ListAccounts(ctx)
	if err != nil || len(accounts) != 1 || accounts[0].Name != "Alex" || accounts[0].LastUsed != 123 {
		t.Fatalf("更新后 = %+v, %v", accounts, err)
	}
	if err := s.DeleteAccount(ctx, id); err != nil {
		t.Fatal(err)
	}
	accounts, err = s.ListAccounts(ctx)
	if err != nil || len(accounts) != 0 {
		t.Fatalf("删除后 = %+v, %v", accounts, err)
	}
}

func TestPersistsAcrossReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveServer(ctx, ServerRecord{Name: "服", Addr: "example.com", Port: 25565}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.ListServers(ctx)
	if err != nil || len(list) != 1 || list[0].Name != "服" {
		t.Fatalf("重开后 = %+v, %v", list, err)
	}
}

func TestCorruptSchemaPreservesBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	broken := []byte("{not json")
	if err := os.WriteFile(path, broken, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("损坏的 state.db 应报错")
	}
	backup, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatalf("应保留备份: %v", err)
	}
	if string(backup) != string(broken) {
		t.Fatalf("备份内容 = %q, want %q", backup, broken)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(broken) {
		t.Fatalf("损坏文件被覆写: %q, %v", got, err)
	}
}

type memBackend struct {
	data   []byte
	bak    []byte
	closed bool
}

func (m *memBackend) Read(context.Context) ([]byte, error) {
	return append([]byte(nil), m.data...), nil
}
func (m *memBackend) Write(_ context.Context, data []byte) error {
	m.data = append([]byte(nil), data...)
	return nil
}
func (m *memBackend) Backup(_ context.Context, data []byte) error {
	m.bak = append([]byte(nil), data...)
	return nil
}
func (m *memBackend) Close() error { m.closed = true; return nil }

func TestOpenWithReplaceableBackend(t *testing.T) {
	ctx := context.Background()
	b := &memBackend{}
	s, err := OpenWithBackend(b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddCategory(ctx, "测试", "#fff"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil || !b.closed {
		t.Fatalf("Close() = %v, closed=%v", err, b.closed)
	}
	if len(b.data) == 0 {
		t.Fatal("数据未写入可替换后端")
	}
}
