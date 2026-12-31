package app

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/ui"
)

func (f *fakeOS) SetText(_ context.Context, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clipboard = text
	return nil
}

func (f *fakeOS) GetText(context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clipboard, nil
}

func (f *fakeOS) SaveFile(_ context.Context, _ platform.FileDialogSpec) (string, error) {
	if f.savePath == "-" {
		return "", platform.ErrDialogCanceled
	}
	return f.savePath, nil
}

func TestStartWiresManagementCommands(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	cmds := a.UI.Commands
	if cmds.ImportMod == nil || cmds.DeleteMod == nil || cmds.DeleteSave == nil ||
		cmds.TrashMod == nil || cmds.TrashSave == nil || cmds.TrashInstance == nil ||
		cmds.ExportSave == nil || cmds.UpdateServer == nil || cmds.DeleteServer == nil ||
		cmds.CopyServerAddr == nil || cmds.ImportInstance == nil || cmds.CopyInstance == nil ||
		cmds.ExportModpack == nil || cmds.SelectSavePath == nil ||
		cmds.RefreshInstances == nil {
		t.Fatal("管理类命令存在未注入项")
	}
}

func TestServerCommandsEditDeleteCopyAddress(t *testing.T) {
	a, fake := newTestApp(t)
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := a.cmdAddServer(ctx, "old", "mc.example.com:25565"); err != nil {
		t.Fatalf("cmdAddServer: %v", err)
	}
	recs, err := a.Store.ListServers(ctx)
	if err != nil || len(recs) != 1 {
		t.Fatalf("ListServers = %+v, %v", recs, err)
	}
	id := recs[0].ID
	if len(a.UI.Servers) != 1 || a.UI.Servers[0].ID != id {
		t.Fatalf("UI 服务器快照缺少稳定 ID: %+v", a.UI.Servers)
	}
	if err := a.cmdUpdateServer(ctx, id, "renamed", "127.0.0.1:25570"); err != nil {
		t.Fatalf("cmdUpdateServer: %v", err)
	}
	recs, _ = a.Store.ListServers(ctx)
	if len(recs) != 1 || recs[0].Name != "renamed" || recs[0].Addr != "127.0.0.1" || recs[0].Port != 25570 {
		t.Fatalf("更新后记录 = %+v", recs)
	}
	if a.UI.Servers[0].Name != "renamed" || a.UI.Servers[0].Addr != "127.0.0.1:25570" {
		t.Fatalf("更新后 UI 快照 = %+v", a.UI.Servers)
	}
	if err := a.cmdCopyServerAddr(ctx, "127.0.0.1:25570"); err != nil {
		t.Fatalf("cmdCopyServerAddr: %v", err)
	}
	if fake.clipboard != "127.0.0.1:25570" {
		t.Fatalf("剪贴板 = %q", fake.clipboard)
	}
	if err := a.cmdCopyServerAddr(ctx, "  "); err == nil {
		t.Fatal("空地址应报错")
	}
	if err := a.cmdDeleteServer(ctx, id); err != nil {
		t.Fatalf("cmdDeleteServer: %v", err)
	}
	recs, _ = a.Store.ListServers(ctx)
	if len(recs) != 0 || len(a.UI.Servers) != 0 {
		t.Fatalf("删除后记录=%+v UI=%+v", recs, a.UI.Servers)
	}
	if err := a.cmdDeleteServer(ctx, id); err == nil {
		t.Fatal("重复删除应报错")
	}
}

func TestInstanceCommandsCopyImportExportAndVersions(t *testing.T) {
	a, _ := newTestApp(t)
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	versionDir := filepath.Join(a.Root, "versions", "1.20.4")
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(versionDir, "1.20.4.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(a.Root, "versions", "junk"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdCreateInstance(ctx, "base", "1.20.4"); err != nil {
		t.Fatalf("cmdCreateInstance: %v", err)
	}
	if err := a.cmdRefreshInstances(ctx); err != nil {
		t.Fatalf("cmdRefreshInstances: %v", err)
	}
	instDir := filepath.Join(a.InstancesDir, "base")
	for _, rel := range []string{"mods/a.jar", "config/options.txt", "saves/World/level.dat"} {
		p := filepath.Join(instDir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(rel), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var baseView *ui.InstanceView
	for i := range a.UI.Instances {
		if a.UI.Instances[i].Name == "base" {
			baseView = &a.UI.Instances[i]
		}
	}
	if baseView == nil || baseView.ModsDir != filepath.Join(instDir, "mods") ||
		baseView.SavesDir != filepath.Join(instDir, "saves") {
		t.Fatalf("实例快照缺少 base 目录: %+v", a.UI.Instances)
	}

	if err := a.cmdCopyInstance(ctx, "base", "copy"); err != nil {
		t.Fatalf("cmdCopyInstance: %v", err)
	}
	if err := a.cmdRefreshInstances(ctx); err != nil {
		t.Fatalf("cmdRefreshInstances: %v", err)
	}
	if _, err := os.Stat(filepath.Join(a.InstancesDir, "copy", "mods", "a.jar")); err != nil {
		t.Fatalf("复制实例缺少文件: %v", err)
	}
	foundCopy := false
	for _, v := range a.UI.Instances {
		if v.Name == "copy" {
			foundCopy = true
		}
	}
	if !foundCopy {
		t.Fatalf("复制后实例快照缺少 copy: %+v", a.UI.Instances)
	}

	modpackDest := filepath.Join(t.TempDir(), "modpack.zip")
	if err := a.cmdExportModpack(ctx, "base", modpackDest); err != nil {
		t.Fatalf("cmdExportModpack: %v", err)
	}
	names := readZipNames(t, modpackDest)
	if !names["modrinth.index.json"] || !names["overrides/mods/a.jar"] || !names["overrides/config/options.txt"] {
		t.Fatalf("整合包内容 = %v", names)
	}
	if names["overrides/saves/World/level.dat"] {
		t.Fatalf("整合包不应包含存档: %v", names)
	}

	fullDest := filepath.Join(t.TempDir(), "full.zip")
	if err := a.cmdExportInstance(ctx, "base", fullDest); err != nil {
		t.Fatalf("cmdExportInstance: %v", err)
	}
	fullNames := readZipNames(t, fullDest)
	if !fullNames["mods/a.jar"] || !fullNames["saves/World/level.dat"] || !fullNames["config/options.txt"] {
		t.Fatalf("完整导出内容 = %v", fullNames)
	}
	if err := a.cmdDeleteInstance(ctx, "base"); err != nil {
		t.Fatalf("cmdDeleteInstance: %v", err)
	}
	name, err := a.cmdImportInstance(ctx, fullDest)
	if err != nil || name != "base" {
		t.Fatalf("cmdImportInstance = %q, %v", name, err)
	}
	if err := a.cmdRefreshInstances(ctx); err != nil {
		t.Fatalf("cmdRefreshInstances: %v", err)
	}
	foundImported := false
	for _, view := range a.UI.Instances {
		if view.Name == "base" {
			foundImported = true
		}
	}
	if !foundImported {
		t.Fatalf("刷新后快照缺少导入实例: %+v", a.UI.Instances)
	}
	if _, err := os.Stat(filepath.Join(a.InstancesDir, "base", "saves", "World", "level.dat")); err != nil {
		t.Fatalf("导入实例缺少存档: %v", err)
	}
	if _, err := a.cmdImportInstance(ctx, fullDest); err == nil {
		t.Fatal("重复导入同名实例应报错")
	}
}

func readZipNames(t *testing.T, path string) map[string]bool {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	return names
}

func modJarBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("fabric.mod.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(`{"schemaVersion":1,"id":"example","version":"1.0.0"}`)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestModAndSaveCommands(t *testing.T) {
	a, _ := newTestApp(t)
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := a.cmdCreateInstance(ctx, "inst", "1.20.4"); err != nil {
		t.Fatalf("cmdCreateInstance: %v", err)
	}
	modPath := filepath.Join(t.TempDir(), "example.jar")
	if err := os.WriteFile(modPath, modJarBytes(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdImportMod(ctx, "inst", modPath); err != nil {
		t.Fatalf("cmdImportMod: %v", err)
	}
	modsDir := filepath.Join(a.InstancesDir, "inst", "mods")
	if _, err := os.Stat(filepath.Join(modsDir, "example.jar")); err != nil {
		t.Fatalf("mod 未导入: %v", err)
	}
	if err := a.cmdDeleteMod(ctx, "inst", "example.jar"); err != nil {
		t.Fatalf("cmdDeleteMod: %v", err)
	}
	if _, err := os.Stat(filepath.Join(modsDir, "example.jar")); !os.IsNotExist(err) {
		t.Fatal("mod 未删除")
	}
	if err := a.cmdDeleteMod(ctx, "inst", "../escape.jar"); err == nil {
		t.Fatal("越界 mod 文件名应报错")
	}

	savesDir := filepath.Join(a.InstancesDir, "inst", "saves")
	saveDir := filepath.Join(savesDir, "World")
	if err := os.MkdirAll(saveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(saveDir, "level.dat"), []byte("level"), 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "World.zip")
	if err := a.cmdExportSave(ctx, "inst", "World", dest); err != nil {
		t.Fatalf("cmdExportSave: %v", err)
	}
	if names := readZipNames(t, dest); !names["World/level.dat"] {
		t.Fatalf("存档导出内容 = %v", names)
	}
	if err := a.cmdDeleteSave(ctx, "inst", "World"); err != nil {
		t.Fatalf("cmdDeleteSave: %v", err)
	}
	if _, err := os.Stat(saveDir); !os.IsNotExist(err) {
		t.Fatal("存档未删除")
	}
	if err := a.cmdDeleteSave(ctx, "inst", "../escape"); err == nil {
		t.Fatal("越界存档 id 应报错")
	}
	if err := a.cmdExportSave(ctx, "inst", "World", ""); err == nil {
		t.Fatal("空导出路径应报错")
	}
}

func TestSelectSaveDialogUsesPlatform(t *testing.T) {
	a, fake := newTestApp(t)
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	fake.savePath = "/tmp/chosen.zip"
	path, err := a.cmdSelectSavePath(ctx, "backup.zip")
	if err != nil || path != "/tmp/chosen.zip" {
		t.Fatalf("cmdSelectSavePath = %q, %v", path, err)
	}
	fake.savePath = "-"
	path, err = a.cmdSelectSavePath(ctx, "backup.zip")
	if err != nil || path != "" {
		t.Fatalf("取消保存 = %q, %v", path, err)
	}
}

func TestDeletingSelectedInstanceReselectsRemaining(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := a.cmdCreateInstance(ctx, "first", "1.20.4"); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdCreateInstance(ctx, "second", "1.20.4"); err != nil {
		t.Fatal(err)
	}
	a.UI.SelectedInstance = "first"
	if err := a.cmdDeleteInstance(ctx, "first"); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdRefreshInstances(ctx); err != nil {
		t.Fatal(err)
	}
	if a.UI.SelectedInstance != "second" {
		t.Fatalf("删除选中实例后 SelectedInstance = %q, want second", a.UI.SelectedInstance)
	}
	if err := a.cmdDeleteInstance(ctx, "second"); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdRefreshInstances(ctx); err != nil {
		t.Fatal(err)
	}
	if a.UI.SelectedInstance != "" {
		t.Fatalf("全部实例删除后 SelectedInstance 应为空，得到 %q", a.UI.SelectedInstance)
	}
}

func TestMultiInstanceCategoryFavoriteAndHiddenCommands(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := a.cmdCreateInstance(ctx, "one", "1.20.4"); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdCreateInstance(ctx, "two", "1.20.4"); err != nil {
		t.Fatal(err)
	}
	findView := func(name string) *ui.InstanceView {
		for i := range a.UI.Instances {
			if a.UI.Instances[i].Name == name {
				return &a.UI.Instances[i]
			}
		}
		return nil
	}

	if err := a.cmdCreateInstanceCategory(ctx, "生存"); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdSetInstanceCategory(ctx, "one", "生存"); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdToggleInstanceFavorite(ctx, "one"); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdRefreshInstances(ctx); err != nil {
		t.Fatal(err)
	}
	if v := findView("one"); v == nil || v.Group != "生存" || !v.Favorite {
		t.Fatalf("指派分类与收藏后视图不符: %+v", findView("one"))
	}

	if err := a.cmdRenameInstance(ctx, "one", "renamed"); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdRefreshInstances(ctx); err != nil {
		t.Fatal(err)
	}
	if v := findView("renamed"); v == nil || v.Group != "生存" || !v.Favorite {
		t.Fatalf("重命名后分类与收藏应迁移到新实例: %+v", findView("renamed"))
	}

	if err := a.cmdRenameInstanceCategory(ctx, "生存", "主玩"); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdRefreshInstances(ctx); err != nil {
		t.Fatal(err)
	}
	if v := findView("renamed"); v == nil || v.Group != "主玩" {
		t.Fatalf("重命名分类后成员分类名应更新: %+v", findView("renamed"))
	}
	catFound := false
	for _, name := range a.UI.InstanceCategories {
		if name == "主玩" {
			catFound = true
		}
	}
	if !catFound {
		t.Fatalf("快照缺少自定义分类列表: %v", a.UI.InstanceCategories)
	}

	if err := a.cmdSetInstanceHidden(ctx, "two", true); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdRefreshInstances(ctx); err != nil {
		t.Fatal(err)
	}
	if v := findView("two"); v == nil || !v.Hidden {
		t.Fatalf("隐藏标记未同步到视图: %+v", findView("two"))
	}

	if err := a.cmdDeleteInstance(ctx, "renamed"); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdDeleteInstanceCategory(ctx, "主玩"); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdRefreshInstances(ctx); err != nil {
		t.Fatal(err)
	}
	if len(a.UI.InstanceCategories) != 0 {
		t.Fatalf("删除分类后快照分类应为空: %v", a.UI.InstanceCategories)
	}
}
