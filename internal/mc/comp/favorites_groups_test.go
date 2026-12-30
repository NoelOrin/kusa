package comp

import (
	"context"
	"testing"
)

func TestFavoriteGroupsLifecycle(t *testing.T) {
	ctx := context.Background()
	store := NewCacheStore(t.TempDir())
	if err := store.SetFavorite(ctx, Favorite{Source: Modrinth, ProjectID: "p1"}, true); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateFavoriteGroup(ctx, "mods"); err != nil {
		t.Fatalf("CreateFavoriteGroup: %v", err)
	}
	if err := store.CreateFavoriteGroup(ctx, "mods"); err == nil {
		t.Fatal("duplicate group should fail")
	}
	if err := store.SetFavoriteGroup(ctx, Modrinth, "p1", "mods"); err != nil {
		t.Fatalf("SetFavoriteGroup: %v", err)
	}
	favs, err := store.Favorites(ctx)
	if err != nil || len(favs) != 1 || favs[0].Group != "mods" {
		t.Fatalf("favorites after move = %+v err=%v", favs, err)
	}
	if err := store.RenameFavoriteGroup(ctx, "mods", "shaders"); err != nil {
		t.Fatalf("RenameFavoriteGroup: %v", err)
	}
	groups, err := store.FavoriteGroups(ctx)
	if err != nil || len(groups) != 1 || groups[0] != "shaders" {
		t.Fatalf("groups after rename = %v err=%v", groups, err)
	}
	favs, _ = store.Favorites(ctx)
	if favs[0].Group != "shaders" {
		t.Fatalf("favorite group after rename = %q", favs[0].Group)
	}
	if err := store.DeleteFavoriteGroup(ctx, "shaders"); err != nil {
		t.Fatalf("DeleteFavoriteGroup: %v", err)
	}
	favs, _ = store.Favorites(ctx)
	if len(favs) != 1 || favs[0].Group != "" {
		t.Fatalf("deleted group favorites should return to default: %+v", favs)
	}
	if err := store.DeleteFavoriteGroup(ctx, ""); err == nil {
		t.Fatal("default group must not be deletable")
	}
}
