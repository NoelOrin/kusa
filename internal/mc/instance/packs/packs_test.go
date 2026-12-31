package packs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPacksLifecycle(t *testing.T) {
	gameDir := t.TempDir()
	ctx := context.Background()

	if items, err := List(ctx, gameDir, KindResourcePacks); err != nil || len(items) != 0 {
		t.Fatalf("初始资源包 = %v err=%v", items, err)
	}
	zipPath := filepath.Join(t.TempDir(), "fresh.zip")
	if err := os.WriteFile(zipPath, []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Import(ctx, gameDir, KindResourcePacks, zipPath); err != nil {
		t.Fatalf("Import: %v", err)
	}
	if err := Import(ctx, gameDir, KindResourcePacks, zipPath); !errors.Is(err, ErrExists) {
		t.Fatalf("重复导入应返回 ErrExists, got %v", err)
	}
	// 目录形态的光影包
	shaderDir := filepath.Join(t.TempDir(), "bsl")
	if err := os.MkdirAll(shaderDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shaderDir, "shaders.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Import(ctx, gameDir, KindShaderPacks, shaderDir); err != nil {
		t.Fatalf("Import(shader): %v", err)
	}
	items, err := List(ctx, gameDir, KindShaderPacks)
	if err != nil || len(items) != 1 || items[0].Name != "bsl" || !items[0].IsDir {
		t.Fatalf("光影包列表 = %+v err=%v", items, err)
	}
	if err := Delete(gameDir, KindResourcePacks, "fresh.zip"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if items, _ := List(ctx, gameDir, KindResourcePacks); len(items) != 0 {
		t.Fatalf("删除后资源包 = %+v", items)
	}
	if _, err := Dir(gameDir, "mods"); err == nil {
		t.Fatal("未知资源目录类型应被拒绝")
	}
}
