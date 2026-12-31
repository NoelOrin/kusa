package ui

import (
	"context"
	"testing"
	"time"
)

func TestInstallAndModpackImportRefreshInstancesAfterCompletion(t *testing.T) {
	s := testState(PageDownloadInstall)
	s.Download.InstanceName = "newpack"
	s.Commands.InstallVersion = func(context.Context, InstallRequest) error { return nil }
	s.Commands.ImportModpack = func(context.Context, string) error { return nil }
	refreshes := 0
	s.Commands.RefreshInstances = func(context.Context) error {
		refreshes++
		s.Instances = append(s.Instances, InstanceView{Name: "newpack", VersionID: "1.20.4"})
		return nil
	}

	s.installVersion()
	waitUI(t, s, func() bool { return refreshes == 1 })
	if s.SelectedInstance != "newpack" {
		t.Fatalf("安装成功后选中实例 = %q, want newpack", s.SelectedInstance)
	}

	s.Download.ModpackPath = "/tmp/newpack.mrpack"
	s.importModpack()
	waitUI(t, s, func() bool { return refreshes >= 2 })
}

func TestInstallCompInvalidatesCachedInstanceMods(t *testing.T) {
	s := testState(PageDownloadMod)
	s.InstanceSettingsDraft.Name = "survival"
	s.instanceModsFor = "survival"
	s.InstanceMods = []ModView{{FileName: "old.jar"}}
	s.Commands.InstallComp = func(context.Context, CompInstallRequest) error { return nil }
	s.Commands.GetInstanceMods = func(context.Context, string) ([]ModView, error) {
		return []ModView{{FileName: "old.jar"}, {FileName: "new.jar"}}, nil
	}
	refreshed := false
	s.Commands.RefreshInstances = func(context.Context) error { refreshed = true; return nil }

	s.installComp(CompFileView{Source: "modrinth", ID: "f1"}, "mod")
	waitUI(t, s, func() bool { return len(s.InstanceMods) == 2 })
	if !refreshed {
		t.Fatal("下载完成后未刷新实例元数据（如 Mod 数量）")
	}
	if s.InstanceMods[1].FileName != "new.jar" {
		t.Fatalf("Mod 列表未刷新: %+v", s.InstanceMods)
	}
}
func TestDataPackInstallRequiresTargetWorldAndPassesIt(t *testing.T) {
	s := testState(PageDownloadDataPack)
	var got CompInstallRequest
	s.Commands.InstallComp = func(_ context.Context, req CompInstallRequest) error { got = req; return nil }
	f := CompFileView{Source: "modrinth", ID: "dp1"}

	s.installComp(f, "datapack")
	if s.LastError == "" || got.ProjectID != "" {
		t.Fatalf("未选目标世界时不应下发安装: err=%q req=%+v", s.LastError, got)
	}

	s.CompTargetWorld = "WorldA"
	s.CompFilesProject = "dp-proj"
	s.installComp(f, "datapack")
	waitUI(t, s, func() bool { return got.ProjectID != "" })
	if got.TargetWorld != "WorldA" || got.Instance != "survival" {
		t.Fatalf("目标参数 = %+v", got)
	}
}
func TestLaunchSelectedDoesNotBlockUIWhileCommandRuns(t *testing.T) {
	s := testState(PageLaunch)
	release := make(chan struct{})
	started := make(chan struct{})
	s.Commands.Launch = func(context.Context, string) error {
		close(started)
		<-release
		return nil
	}
	done := make(chan struct{})
	go func() { s.launchSelected(); close(done) }()
	select {
	case <-done:
	case <-time.After(300 * time.Millisecond):
		close(release)
		t.Fatal("launchSelected 阻塞了 UI 线程")
	}
	<-started
	close(release)
}
