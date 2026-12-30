package ui

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestServerEditDeleteCopyCommands(t *testing.T) {
	s := testState(PageMultiplayer)
	s.Servers = []ServerView{
		{ID: 10, Name: "main", Addr: "localhost:25565"},
		{ID: 11, Name: "second", Addr: "localhost:25566"},
	}
	var gotID int64
	var gotName, gotAddr string
	s.Commands.UpdateServer = func(ctx context.Context, id int64, name, addr string) error {
		gotID, gotName, gotAddr = id, name, addr
		return nil
	}
	s.ServerEditID = 10
	s.ServerEditDraft = ServerDraft{Name: "renamed", Addr: "localhost:25570"}
	s.saveServerEdit()
	if gotID != 10 || gotName != "renamed" || gotAddr != "localhost:25570" {
		t.Fatalf("UpdateServer 参数 = %d/%q/%q", gotID, gotName, gotAddr)
	}
	if s.ServerEditID != 0 || s.ServerEditDraft != (ServerDraft{}) {
		t.Fatalf("保存后应退出编辑态: id=%d draft=%+v", s.ServerEditID, s.ServerEditDraft)
	}

	var copied string
	s.Commands.CopyServerAddr = func(ctx context.Context, addr string) error {
		copied = addr
		return nil
	}
	s.copyServerAddr("localhost:25565")
	if copied != "localhost:25565" {
		t.Fatalf("CopyServerAddr 参数 = %q", copied)
	}

	var deleted int64
	s.Commands.DeleteServer = func(ctx context.Context, id int64) error {
		deleted = id
		return nil
	}
	s.ServerEditID = 10
	s.deleteServer(10)
	if deleted != 10 {
		t.Fatalf("DeleteServer 参数 = %d", deleted)
	}
	if len(s.Servers) != 1 || s.Servers[0].ID != 11 || s.ServerEditID != 0 {
		t.Fatalf("删除后状态 = %+v editID=%d", s.Servers, s.ServerEditID)
	}
}

func TestServerAutoPingLimitsConcurrencyAndReportsFailure(t *testing.T) {
	s := testState(PageMultiplayer)
	s.Servers = nil
	for i := int64(1); i <= 8; i++ {
		s.Servers = append(s.Servers, ServerView{ID: i, Name: "srv", Addr: "host:" + string(rune('0'+i))})
	}
	var mu sync.Mutex
	active, maxActive, calls := 0, 0, 0
	s.Commands.PingServer = func(ctx context.Context, id int64, addr string) (ServerView, error) {
		mu.Lock()
		active++
		calls++
		if active > maxActive {
			maxActive = active
		}
		mu.Unlock()
		time.Sleep(5 * time.Millisecond)
		mu.Lock()
		active--
		mu.Unlock()
		if id == 3 {
			return ServerView{ID: id, Name: addr, Addr: addr, Err: "connection refused"}, nil
		}
		return ServerView{ID: id, Name: addr, Addr: addr, Online: 1, Max: 20, LatencyMS: 30}, nil
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		s.autoPingServers()
		s.drainEvents()
		mu.Lock()
		done := calls == 8 && len(s.serverPinging) == 0 && len(s.serverPinged) == 8
		mu.Unlock()
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("自动 Ping 未在期限内完成: calls=%d pinging=%v", calls, s.serverPinging)
		}
		time.Sleep(2 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if maxActive > maxConcurrentServerPings {
		t.Fatalf("并发数 %d 超过上限 %d", maxActive, maxConcurrentServerPings)
	}
	for _, srv := range s.Servers {
		if srv.ID == 3 {
			if srv.Err != "connection refused" {
				t.Fatalf("失败结果未写入: %+v", srv)
			}
			continue
		}
		if srv.LatencyMS != 30 || srv.Online != 1 || srv.Err != "" {
			t.Fatalf("Ping 结果未写回: %+v", srv)
		}
	}
}

func TestInstanceCrudActions(t *testing.T) {
	s := testState(PageInstances)

	// 复制实例
	s.InstanceSettingsDraft = draftFromInstance(s.Instances[0])
	s.InstanceSettingsDraft.CopyName = "survival-copy"
	var from, to string
	s.Commands.CopyInstance = func(ctx context.Context, f, tName string) error {
		from, to = f, tName
		return nil
	}
	s.copyInstance()
	if from != "survival" || to != "survival-copy" {
		t.Fatalf("CopyInstance 参数 = %q/%q", from, to)
	}
	if s.SelectedInstance != "survival-copy" || s.InstanceSettingsDraft.Name != "survival-copy" ||
		s.InstanceSettingsDraft.CopyName != "" {
		t.Fatalf("复制后状态 = selected=%q draft=%+v", s.SelectedInstance, s.InstanceSettingsDraft)
	}

	// 导入实例压缩包
	s.Commands.SelectFile = func(ctx context.Context) (string, error) { return "/tmp/pack.zip", nil }
	var importedPath string
	refreshed := false
	s.Commands.ImportInstance = func(ctx context.Context, path string) (string, error) {
		importedPath = path
		return "imported", nil
	}
	s.Commands.RefreshInstances = func(ctx context.Context) error {
		refreshed = true
		return nil
	}
	s.importInstance()
	waitUI(t, s, func() bool { return s.SelectedInstance == "imported" })
	if importedPath != "/tmp/pack.zip" || !refreshed {
		t.Fatalf("ImportInstance 路径 = %q refreshed=%v", importedPath, refreshed)
	}

	// 导出整合包
	s.InstanceSettingsDraft = draftFromInstance(InstanceView{Name: "survival"})
	var modpackDest, modpackName, lastDefault string
	s.Commands.SelectSavePath = func(ctx context.Context, defaultName string) (string, error) {
		lastDefault = defaultName
		return "/tmp/survival-modpack.zip", nil
	}
	s.Commands.ExportModpack = func(ctx context.Context, name, dest string) error {
		modpackName, modpackDest = name, dest
		return nil
	}
	s.exportModpack()
	waitUI(t, s, func() bool { return modpackDest != "" })
	if modpackName != "survival" || modpackDest != "/tmp/survival-modpack.zip" || lastDefault != "survival-modpack.zip" {
		t.Fatalf("ExportModpack 参数 = %q/%q default=%q", modpackName, modpackDest, lastDefault)
	}

	// 导出完整实例也走保存对话框
	var instanceDest string
	s.Commands.ExportInstance = func(ctx context.Context, name, dest string) error {
		instanceDest = dest
		return nil
	}
	s.exportInstance()
	waitUI(t, s, func() bool { return instanceDest != "" })
	if instanceDest != "/tmp/survival-modpack.zip" || lastDefault != "survival.zip" {
		t.Fatalf("ExportInstance 目标 = %q default=%q", instanceDest, lastDefault)
	}
}

func TestModsImportDeleteAndOpenDir(t *testing.T) {
	s := testState(PageInstanceSettings)
	s.InstanceSettingsDraft = draftFromInstance(s.Instances[0])
	s.InstanceSettingsDraft.ModsDir = "/games/survival/mods"
	getCalls := 0
	s.Commands.GetInstanceMods = func(ctx context.Context, instance string) ([]ModView, error) {
		getCalls++
		return []ModView{{FileName: "a.jar", Name: "A", Version: "1.0", Enabled: true}}, nil
	}
	s.Commands.SelectFile = func(ctx context.Context) (string, error) { return "/tmp/a.jar", nil }
	var importedInstance, importedPath string
	s.Commands.ImportMod = func(ctx context.Context, instance, path string) error {
		importedInstance, importedPath = instance, path
		return nil
	}
	s.importMod()
	waitUI(t, s, func() bool { return len(s.InstanceMods) == 1 })
	if importedInstance != "survival" || importedPath != "/tmp/a.jar" {
		t.Fatalf("ImportMod 参数 = %q/%q", importedInstance, importedPath)
	}

	var deletedInstance, deletedFile string
	s.Commands.DeleteMod = func(ctx context.Context, instance, fileName string) error {
		deletedInstance, deletedFile = instance, fileName
		return nil
	}
	s.deleteMod(ModView{FileName: "a.jar"})
	if !s.confirmAccept() {
		t.Fatal("删除 Mod 应先弹出确认弹窗")
	}
	waitUI(t, s, func() bool { return getCalls >= 2 })
	if deletedInstance != "survival" || deletedFile != "a.jar" {
		t.Fatalf("DeleteMod 参数 = %q/%q", deletedInstance, deletedFile)
	}

	var revealed string
	s.Commands.RevealPath = func(ctx context.Context, path string) error {
		revealed = path
		return nil
	}
	s.openModsDir()
	if revealed != "/games/survival/mods" {
		t.Fatalf("RevealPath 参数 = %q", revealed)
	}
}

func TestSaveDeleteAndExportActions(t *testing.T) {
	s := testState(PageSaves)
	s.Saves = []SaveView{{ID: "World", Name: "World"}, {ID: "Other", Name: "Other"}}
	var exportInstance, exportID, exportDest string
	s.Commands.SelectSavePath = func(ctx context.Context, defaultName string) (string, error) {
		if defaultName != "World.zip" {
			t.Errorf("默认文件名 = %q", defaultName)
		}
		return "/tmp/World.zip", nil
	}
	s.Commands.ExportSave = func(ctx context.Context, instance, id, dest string) error {
		exportInstance, exportID, exportDest = instance, id, dest
		return nil
	}
	s.exportSave(s.Saves[0])
	waitUI(t, s, func() bool { return exportDest != "" })
	if exportInstance != "survival" || exportID != "World" || exportDest != "/tmp/World.zip" {
		t.Fatalf("ExportSave 参数 = %q/%q/%q", exportInstance, exportID, exportDest)
	}

	var deleteInstance, deleteID string
	s.Commands.DeleteSave = func(ctx context.Context, instance, id string) error {
		deleteInstance, deleteID = instance, id
		return nil
	}
	s.deleteSave("World")
	if !s.confirmAccept() {
		t.Fatal("删除存档应先弹出确认弹窗")
	}
	if deleteInstance != "survival" || deleteID != "World" {
		t.Fatalf("DeleteSave 参数 = %q/%q", deleteInstance, deleteID)
	}
	if len(s.Saves) != 1 || s.Saves[0].ID != "Other" {
		t.Fatalf("删除后列表 = %+v", s.Saves)
	}
}
