package app

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/NoelOrin/kusa/internal/mc/instance/packs"
	"github.com/NoelOrin/kusa/internal/mc/saves"
)

// testSkinPNG 生成一张 64×64 的合法皮肤 PNG。
func testSkinPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 80, G: 160, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// 离线账号：查看皮肤不报错、可上传本地皮肤并回读纹理字节。
func TestOfflineSkinLifecycle(t *testing.T) {
	a, ctx := newGapFixApp(t)
	acc, err := a.cmdLoginAccount(ctx, "offline", "steve", "", "")
	if err != nil {
		t.Fatalf("login offline: %v", err)
	}
	view, err := a.cmdGetAccountSkin(ctx, acc.ID)
	if err != nil {
		t.Fatalf("cmdGetAccountSkin(offline): %v", err)
	}
	if view.PlayerName != "steve" || view.TextureURL != "" || view.Model != "classic" {
		t.Fatalf("初始离线皮肤视图异常: %+v", view)
	}
	if _, err := a.cmdGetAccountSkinImage(ctx, acc.ID); err == nil {
		t.Fatal("未设置本地皮肤时读取纹理应报错")
	}
	path := filepath.Join(t.TempDir(), "skin.png")
	if err := os.WriteFile(path, testSkinPNG(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdUploadAccountSkin(ctx, acc.ID, path, "slim"); err != nil {
		t.Fatalf("cmdUploadAccountSkin(offline): %v", err)
	}
	view, err = a.cmdGetAccountSkin(ctx, acc.ID)
	if err != nil {
		t.Fatalf("cmdGetAccountSkin after upload: %v", err)
	}
	if view.Model != "slim" || view.TextureURL == "" {
		t.Fatalf("上传后皮肤视图异常: %+v", view)
	}
	data, err := a.cmdGetAccountSkinImage(ctx, acc.ID)
	if err != nil || len(data) == 0 {
		t.Fatalf("cmdGetAccountSkinImage(offline): len=%d err=%v", len(data), err)
	}
	// 非 PNG 文件被拒绝
	bad := filepath.Join(t.TempDir(), "bad.png")
	if err := os.WriteFile(bad, []byte("not a png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdUploadAccountSkin(ctx, acc.ID, bad, "classic"); err == nil {
		t.Fatal("非法 PNG 应被拒绝")
	}
}

// 实例资源包/光影/投影：导入、列表、删除。
func TestInstancePacksApp(t *testing.T) {
	a, ctx := newGapFixApp(t)
	if err := a.cmdCreateInstance(ctx, "packs-inst", "1.20.4"); err != nil {
		t.Fatalf("cmdCreateInstance: %v", err)
	}
	zip := filepath.Join(t.TempDir(), "cool.zip")
	if err := os.WriteFile(zip, []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdImportInstancePack(ctx, "packs-inst", packs.KindResourcePacks, zip); err != nil {
		t.Fatalf("import resourcepack: %v", err)
	}
	if err := a.cmdImportInstancePack(ctx, "packs-inst", packs.KindSchematics, zip); err != nil {
		t.Fatalf("import schematic: %v", err)
	}
	list, err := a.cmdListInstancePacks(ctx, "packs-inst", packs.KindResourcePacks)
	if err != nil || len(list.Packs) != 1 || list.Packs[0].Name != "cool.zip" || list.Dir == "" {
		t.Fatalf("资源包列表异常: %+v err=%v", list, err)
	}
	// 重复导入报错
	if err := a.cmdImportInstancePack(ctx, "packs-inst", packs.KindResourcePacks, zip); !errors.Is(err, packs.ErrExists) {
		t.Fatalf("重复导入应返回 ErrExists, got %v", err)
	}
	if err := a.cmdDeleteInstancePack(ctx, "packs-inst", packs.KindResourcePacks, "cool.zip"); err != nil {
		t.Fatalf("delete resourcepack: %v", err)
	}
	list, err = a.cmdListInstancePacks(ctx, "packs-inst", packs.KindResourcePacks)
	if err != nil || len(list.Packs) != 0 {
		t.Fatalf("删除后资源包列表异常: %+v err=%v", list, err)
	}
}

// 实例截图：列表、读取、删除与非法文件名拒绝。
func TestInstanceScreenshots(t *testing.T) {
	a, ctx := newGapFixApp(t)
	if err := a.cmdCreateInstance(ctx, "shot-inst", "1.20.4"); err != nil {
		t.Fatalf("cmdCreateInstance: %v", err)
	}
	layout, err := a.instances.Layout("shot-inst")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(layout.GameDir, "screenshots")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "2026-12-31_12.00.00.png"), testSkinPNG(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	list, err := a.cmdListInstanceScreenshots(ctx, "shot-inst")
	if err != nil || len(list.Shots) != 1 || list.Shots[0].Name != "2026-12-31_12.00.00.png" {
		t.Fatalf("截图列表异常: %+v err=%v", list, err)
	}
	data, err := a.cmdReadInstanceScreenshot(ctx, "shot-inst", list.Shots[0].Name)
	if err != nil || len(data) == 0 {
		t.Fatalf("读取截图失败: len=%d err=%v", len(data), err)
	}
	for _, bad := range []string{"../evil.png", "sub/a.png", "x.txt", ""} {
		if _, err := a.cmdReadInstanceScreenshot(ctx, "shot-inst", bad); err == nil {
			t.Fatalf("非法截图名 %q 应被拒绝", bad)
		}
	}
	if err := a.cmdDeleteInstanceScreenshot(ctx, "shot-inst", list.Shots[0].Name); err != nil {
		t.Fatalf("删除截图失败: %v", err)
	}
	list, err = a.cmdListInstanceScreenshots(ctx, "shot-inst")
	if err != nil || len(list.Shots) != 0 {
		t.Fatalf("删除后截图列表异常: %+v err=%v", list, err)
	}
}

// 存档组织：重命名、复制、数据包导入/删除经 app 层贯通。
func TestSaveOrganizeApp(t *testing.T) {
	a, ctx := newGapFixApp(t)
	if err := a.cmdCreateInstance(ctx, "save-inst", "1.20.4"); err != nil {
		t.Fatalf("cmdCreateInstance: %v", err)
	}
	layout, err := a.instances.Layout("save-inst")
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(layout.SavesDir, "World")
	if err := os.MkdirAll(filepath.Join(src, "datapacks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "level.dat"), []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdRenameSave(ctx, "save-inst", "World", "World2"); err != nil {
		t.Fatalf("cmdRenameSave: %v", err)
	}
	if err := a.cmdCopySave(ctx, "save-inst", "World2", "WorldCopy"); err != nil {
		t.Fatalf("cmdCopySave: %v", err)
	}
	dp := filepath.Join(t.TempDir(), "pack.zip")
	if err := os.WriteFile(dp, []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdImportSaveDatapack(ctx, "save-inst", "World2", dp); err != nil {
		t.Fatalf("cmdImportSaveDatapack: %v", err)
	}
	dps, err := a.cmdListSaveDatapacks(ctx, "save-inst", "World2")
	if err != nil || len(dps) != 1 || dps[0].Name != "pack.zip" {
		t.Fatalf("数据包列表异常: %+v err=%v", dps, err)
	}
	if err := a.cmdDeleteSaveDatapack(ctx, "save-inst", "World2", "pack.zip"); err != nil {
		t.Fatalf("cmdDeleteSaveDatapack: %v", err)
	}
	if _, err := saves.Scan(ctx, layout.SavesDir); err != nil && !errors.Is(err, saves.ErrNotFound) {
		var scanErr *saves.ScanError
		if !errors.As(err, &scanErr) && len(dps) == 0 {
			t.Fatalf("unexpected scan err: %v", err)
		}
	}
}

// 重装命令：空实例名与不存在的实例都应前置报错（不触网）。
func TestReinstallInstanceValidation(t *testing.T) {
	a, ctx := newGapFixApp(t)
	if err := a.cmdReinstallInstance(ctx, " "); err == nil {
		t.Fatal("空实例名应报错")
	}
	if err := a.cmdReinstallInstance(ctx, "no-such-instance"); err == nil {
		t.Fatal("不存在的实例应报错")
	}
}
