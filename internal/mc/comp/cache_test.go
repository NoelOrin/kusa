package comp

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCacheStoreProjectHitExpireAndCorrupt(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cs := NewCacheStore(dir)
	base := time.Unix(1_700_000_000, 0)
	now := base
	cs.now = func() time.Time { return now }
	p := Project{Source: Modrinth, ID: "p1", Title: "Sodium"}

	if err := cs.PutProject(ctx, p); err != nil {
		t.Fatalf("PutProject() 出错: %v", err)
	}
	got, ok, err := cs.GetProject(ctx, Modrinth, "p1")
	if err != nil || !ok {
		t.Fatalf("GetProject() = (%+v, %v, %v)，期望命中", got, ok, err)
	}
	if got.Title != "Sodium" {
		t.Errorf("缓存 Project.Title = %q，期望 Sodium", got.Title)
	}

	// 超过 30 分钟 TTL 后未命中且清理过期文件。
	now = base.Add(31 * time.Minute)
	if _, ok, err := cs.GetProject(ctx, Modrinth, "p1"); err != nil || ok {
		t.Fatalf("过期后 GetProject() = (ok=%v, err=%v)，期望未命中", ok, err)
	}

	// 损坏缓存按未命中处理并删除坏文件。
	path := filepath.Join(dir, "projects", string(Modrinth), "p1.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := cs.GetProject(ctx, Modrinth, "p1"); err != nil || ok {
		t.Fatalf("损坏缓存 GetProject() = (ok=%v, err=%v)，期望未命中且无错误", ok, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("损坏缓存文件应被删除，stat err = %v", err)
	}
}

func TestCacheStoreFilesAndWriteFailure(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cs := NewCacheStore(dir)
	files := []File{{ID: "f1", Name: "a.jar", URL: "https://example.com/a.jar", Size: 1, ReleaseType: Release}}
	if err := cs.PutFiles(ctx, Modrinth, "p1", files); err != nil {
		t.Fatalf("PutFiles() 出错: %v", err)
	}
	got, ok, err := cs.GetFiles(ctx, Modrinth, "p1")
	if err != nil || !ok || len(got) != 1 || got[0].ID != "f1" {
		t.Fatalf("GetFiles() = (%+v, %v, %v)", got, ok, err)
	}

	// root 是普通文件时写入必然失败，错误必须显式返回。
	badRoot := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(badRoot, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	bad := NewCacheStore(badRoot)
	if err := bad.PutProject(ctx, Project{Source: Modrinth, ID: "p1"}); err == nil {
		t.Fatal("写入失败应返回错误")
	}
	if err := bad.SetFavorite(ctx, Favorite{Source: Modrinth, ProjectID: "p1"}, true); err == nil {
		t.Fatal("收藏写入失败应返回错误")
	}
}

func TestCacheStoreFavorites(t *testing.T) {
	ctx := context.Background()
	cs := NewCacheStore(t.TempDir())
	cs.now = func() time.Time { return time.Unix(1_700_000_000, 0) }

	if err := cs.SetFavorite(ctx, Favorite{Source: Modrinth, ProjectID: "p1"}, true); err != nil {
		t.Fatalf("SetFavorite(on) 出错: %v", err)
	}
	if err := cs.SetFavorite(ctx, Favorite{Source: CurseForge, ProjectID: "2"}, true); err != nil {
		t.Fatalf("SetFavorite(on) 出错: %v", err)
	}
	favs, err := cs.Favorites(ctx)
	if err != nil || len(favs) != 2 {
		t.Fatalf("Favorites() = (%+v, %v)，期望 2 条", favs, err)
	}
	if favs[0].AddedAt.IsZero() {
		t.Error("收藏 AddedAt 不应为零值")
	}
	if err := cs.SetFavorite(ctx, Favorite{Source: Modrinth, ProjectID: "p1"}, false); err != nil {
		t.Fatalf("SetFavorite(off) 出错: %v", err)
	}
	favs, err = cs.Favorites(ctx)
	if err != nil || len(favs) != 1 || favs[0].ProjectID != "2" {
		t.Fatalf("取消收藏后 Favorites() = (%+v, %v)", favs, err)
	}
	// 重复开启不产生重复条目。
	if err := cs.SetFavorite(ctx, Favorite{Source: CurseForge, ProjectID: "2"}, true); err != nil {
		t.Fatal(err)
	}
	favs, _ = cs.Favorites(ctx)
	if len(favs) != 1 {
		t.Fatalf("重复收藏后条目数 = %d，期望 1", len(favs))
	}
}
