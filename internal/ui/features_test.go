package ui

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func TestCompSearchLoadsResultsAndFiles(t *testing.T) {
	s := testState(PageDownloadMod)
	s.CompSource = "modrinth"
	s.CompSearch = "sodium"
	var got CompQuery
	s.Commands.SearchComp = func(ctx context.Context, q CompQuery) ([]CompProjectView, int, error) {
		got = q
		return []CompProjectView{{Source: "modrinth", ID: "AANobbMI", Title: "Sodium"}}, 1, nil
	}
	var fileProject string
	s.Commands.CompFiles = func(ctx context.Context, source, projectID string) ([]CompFileView, error) {
		fileProject = projectID
		return []CompFileView{{Source: source, ID: "file-1", Name: "sodium.jar"}}, nil
	}
	s.searchComp()
	waitUI(t, s, func() bool { return len(s.CompResults) == 1 })
	if got.ProjectType != "mod" || got.Source != "modrinth" || got.Search != "sodium" ||
		got.Sort != "relevance" || got.Page != 1 || got.PageSize != compPageSize {
		t.Fatalf("SearchComp 参数 = %+v", got)
	}
	if s.CompResultsPage != PageDownloadMod || s.CompTotal != 1 {
		t.Fatalf("搜索结果状态 = %+v total=%d", s.CompResults, s.CompTotal)
	}
	s.loadCompFiles("modrinth", "AANobbMI")
	waitUI(t, s, func() bool { return len(s.CompFiles) == 1 })
	if fileProject != "AANobbMI" || s.CompFilesProject != "AANobbMI" {
		t.Fatalf("CompFiles 项目 = %q/%q", fileProject, s.CompFilesProject)
	}
}

func TestCompFavoriteToggleUpdatesResult(t *testing.T) {
	s := testState(PageDownloadMod)
	s.CompResults = []CompProjectView{{Source: "modrinth", ID: "AANobbMI", Title: "Sodium"}}
	var on bool
	s.Commands.ToggleCompFavorite = func(ctx context.Context, source, projectID, title, summary string, fav bool) error {
		on = fav
		return nil
	}
	s.toggleCompFavorite(s.CompResults[0], true)
	if !on || !s.CompResults[0].Favorite {
		t.Fatalf("收藏未更新: on=%v results=%+v", on, s.CompResults)
	}
}

func TestLoginAccountAsyncUpdatesActiveAccount(t *testing.T) {
	s := NewState(i18n.LangChinese)
	s.AccountDraft = AccountDraft{Method: "offline", Username: "Steve"}
	var method, username string
	s.Commands.LoginAccount = func(ctx context.Context, m, u, p, srv string) (AccountView, error) {
		method, username = m, u
		return AccountView{ID: "uuid-1", Method: m, Username: u}, nil
	}
	s.Commands.ListAccounts = func(ctx context.Context) ([]AccountView, string, error) {
		return []AccountView{{ID: "uuid-1", Method: "offline", Username: "Steve"}}, "uuid-1", nil
	}
	s.loginAccount()
	waitUI(t, s, func() bool { return s.ActiveAccountID == "uuid-1" && len(s.Accounts) == 1 })
	if method != "offline" || username != "Steve" || s.AccountName != "Steve" {
		t.Fatalf("登录状态 = %s/%s name=%s", method, username, s.AccountName)
	}
}

func TestInstanceSettingsAndSavesActions(t *testing.T) {
	s := testState(PageInstanceSettings)
	s.Commands.SaveInstance = func(ctx context.Context, v InstanceSettingsView) error {
		if v.Name != "survival" || v.MemoryMode != memory.InstanceCustom || v.MemoryMB != 4096 || !v.Isolated ||
			v.WindowWidth != 1280 || v.WindowHeight != 720 || v.Fullscreen != FullscreenOn ||
			v.AutoJoinServer != "mc.example.com:25566" {
			t.Errorf("SaveInstance 参数 = %+v", v)
		}
		return nil
	}
	s.Instances[0].WindowWidth = 1280
	s.Instances[0].WindowHeight = 720
	s.Instances[0].Fullscreen = FullscreenInherit
	s.InstanceSettingsDraft = draftFromInstance(s.Instances[0])
	s.InstanceSettingsDraft.MemoryMode = memory.InstanceCustom
	s.InstanceSettingsDraft.MemoryMB = 4096
	s.InstanceSettingsDraft.Isolated = true
	s.InstanceSettingsDraft.Fullscreen = FullscreenOn
	s.InstanceSettingsDraft.AutoJoinServer = "mc.example.com:25566"
	s.saveInstanceSettings()
	if s.LastError != "" {
		t.Fatalf("SaveInstance 失败: %s", s.LastError)
	}

	s.Commands.ListSaves = func(ctx context.Context, instance string) ([]SaveView, error) {
		if instance != "survival" {
			t.Errorf("ListSaves 实例 = %q", instance)
		}
		return []SaveView{{ID: "world1", Name: "World", GameMode: "survival"}}, nil
	}
	s.loadSaves()
	waitUI(t, s, func() bool { return len(s.Saves) == 1 })
	if s.Saves[0].Name != "World" {
		t.Fatalf("Saves = %+v", s.Saves)
	}
}

func TestInstallJavaRefreshesRuntimeList(t *testing.T) {
	s := testState(PageSetupJava)
	s.SettingsDraft.JavaPath = ""
	var major int
	s.Commands.InstallJava = func(ctx context.Context, m int) (JavaView, error) {
		major = m
		return JavaView{Path: "/data/java/17/bin/java", Version: "17.0.9", Major: 17, Source: JavaSourceManaged}, nil
	}
	s.Commands.ListJava = func(ctx context.Context) ([]JavaView, error) {
		return []JavaView{{Path: "/data/java/17/bin/java", Version: "17.0.9", Major: 17, Source: JavaSourceManaged}}, nil
	}
	s.installJava(17)
	waitUI(t, s, func() bool { return len(s.JavaRuntimes) == 1 })
	if major != 17 || s.JavaRuntimes[0].Source != JavaSourceManaged || s.LastError != "" {
		t.Fatalf("InstallJava 状态 = %d/%+v/%q", major, s.JavaRuntimes, s.LastError)
	}
}

func TestTasksSnapshotRefreshesEachFrame(t *testing.T) {
	s := NewState(i18n.LangChinese)
	s.Commands.SnapshotTasks = func() TaskSnapshotView {
		return TaskSnapshotView{Tasks: []TaskView{{ID: 1, Name: "t", Status: "running"}}, SpeedBPS: 1024, Active: 1}
	}
	s.refreshLiveState()
	if s.Tasks.Active != 1 || s.Tasks.SpeedBPS != 1024 || len(s.Tasks.Tasks) != 1 {
		t.Fatalf("Tasks = %+v", s.Tasks)
	}
}

func TestCompProjectTypeMapping(t *testing.T) {
	cases := map[Page]string{
		PageDownloadMod: "mod", PageDownloadModpack: "modpack",
		PageDownloadDataPack: "datapack", PageDownloadResourcePack: "resourcepack",
		PageDownloadShader: "shader", PageDownloadWorld: "world",
	}
	for page, want := range cases {
		got, ok := compProjectType(page)
		if !ok || got != want {
			t.Fatalf("compProjectType(%v) = %q/%v，期望 %q", page, got, ok, want)
		}
	}
	if _, ok := compProjectType(PageDownloadInstall); ok {
		t.Fatal("安装页不应有资源项目类型")
	}
}

func TestCompPaginationSortAndResultRetention(t *testing.T) {
	s := testState(PageDownloadMod)
	s.CompSearch = "sodium"
	s.CompSort = "downloads"
	var queries []CompQuery
	s.Commands.SearchComp = func(ctx context.Context, q CompQuery) ([]CompProjectView, int, error) {
		queries = append(queries, q)
		return []CompProjectView{{Source: "modrinth", ID: "p", Title: q.Search}}, 45, nil
	}
	s.searchComp()
	waitUI(t, s, func() bool { return len(queries) == 1 && !s.CompSearching })
	if got := queries[0]; got.Sort != "downloads" || got.Page != 1 || got.PageSize != compPageSize {
		t.Fatalf("首次查询 = %+v", got)
	}
	if s.compTotalPages() != 3 || s.CompPage != 1 || s.CompResultPage != 1 {
		t.Fatalf("分页状态 = page %d result %d pages %d", s.CompPage, s.CompResultPage, s.compTotalPages())
	}
	s.compNextPage()
	waitUI(t, s, func() bool { return len(queries) == 2 && !s.CompSearching })
	if got := queries[1]; got.Page != 2 || got.Sort != "downloads" {
		t.Fatalf("下一页查询 = %+v", got)
	}
	if s.CompPage != 2 || len(s.CompResults) != 1 {
		t.Fatalf("下一页结果状态 = page %d results %+v", s.CompPage, s.CompResults)
	}
	s.compNextPage()
	waitUI(t, s, func() bool { return len(queries) == 3 && !s.CompSearching })
	if s.CompPage != 3 {
		t.Fatalf("末页页码 = %d", s.CompPage)
	}
	s.compNextPage()
	if len(queries) != 3 {
		t.Fatal("末页不应再请求下一页")
	}
	s.compPrevPage()
	waitUI(t, s, func() bool { return len(queries) == 4 && !s.CompSearching })
	if got := queries[3]; got.Page != 2 || s.CompPage != 2 {
		t.Fatalf("上一页查询 = %+v page=%d", got, s.CompPage)
	}
}

func TestCompPageErrorRestoresPageAndKeepsResults(t *testing.T) {
	s := testState(PageDownloadMod)
	s.CompResults = []CompProjectView{{Source: "modrinth", ID: "keep", Title: "Keep"}}
	s.CompResultsPage = PageDownloadMod
	s.CompTotal = 45
	s.CompPage = 1
	s.CompResultPage = 1
	s.Commands.SearchComp = func(ctx context.Context, q CompQuery) ([]CompProjectView, int, error) {
		return nil, 0, errors.New("boom")
	}
	s.CompPage = 2
	s.searchComp()
	waitUI(t, s, func() bool { return !s.CompSearching && s.CompPage == 1 })
	if len(s.CompResults) != 1 || s.CompResults[0].ID != "keep" {
		t.Fatalf("失败后应保留旧结果: %+v", s.CompResults)
	}
}

func TestWorldSearchFallsBackToCurseForge(t *testing.T) {
	s := testState(PageDownloadWorld)
	s.CompSource = "modrinth"
	var got CompQuery
	s.Commands.SearchComp = func(ctx context.Context, q CompQuery) ([]CompProjectView, int, error) {
		got = q
		return nil, 0, nil
	}
	s.searchComp()
	waitUI(t, s, func() bool { return !s.CompSearching })
	if got.Source != "curseforge" || got.ProjectType != "world" || s.CompSource != "curseforge" {
		t.Fatalf("世界检索应回退 CurseForge: %+v source=%q", got, s.CompSource)
	}
}

func TestMinecraftVersionsLoadErrorAndRetry(t *testing.T) {
	s := testState(PageDownloadInstall)
	calls := 0
	fail := true
	s.Commands.ListVersions = func(ctx context.Context) ([]VersionOptionView, error) {
		calls++
		if fail {
			return nil, errors.New("offline")
		}
		return []VersionOptionView{{ID: "1.20.4", Type: "release"}}, nil
	}
	s.ensureMinecraftVersions()
	waitUI(t, s, func() bool { return !s.VersionsLoading && s.VersionsErr != "" })
	if calls != 1 || s.VersionsErr != "offline" {
		t.Fatalf("加载失败状态 = calls %d err %q", calls, s.VersionsErr)
	}
	s.ensureMinecraftVersions()
	if calls != 1 {
		t.Fatal("失败状态下不应每帧重试")
	}
	fail = false
	s.retryMinecraftVersions()
	waitUI(t, s, func() bool { return s.versionsLoaded && len(s.MinecraftVersions) == 1 })
	if s.VersionsErr != "" || s.MinecraftVersions[0].ID != "1.20.4" {
		t.Fatalf("重试结果 = %+v err=%q", s.MinecraftVersions, s.VersionsErr)
	}
	s.ensureMinecraftVersions()
	if calls != 2 {
		t.Fatal("已加载后不应重复请求")
	}
}

func TestLoaderVersionsLoadErrorRetryAndKeyChange(t *testing.T) {
	s := testState(PageDownloadInstall)
	s.installLoaderOpen = "fabric"
	s.Download.VersionID = "1.20.4"
	var gotLoader, gotVersion string
	calls := 0
	fail := true
	s.Commands.ListLoaderVersions = func(ctx context.Context, loaderID, gameVersion string) ([]LoaderVersionView, error) {
		calls++
		gotLoader, gotVersion = loaderID, gameVersion
		if fail {
			return nil, errors.New("loader offline")
		}
		return []LoaderVersionView{{Version: "0.15.11", ReleaseType: "stable"}}, nil
	}
	s.ensureLoaderVersions()
	waitUI(t, s, func() bool { return !s.LoaderVersionsLoading && s.LoaderVersionsErr != "" })
	if gotLoader != "fabric" || gotVersion != "1.20.4" || calls != 1 {
		t.Fatalf("加载器请求 = %q/%q calls=%d", gotLoader, gotVersion, calls)
	}
	s.ensureLoaderVersions()
	if calls != 1 {
		t.Fatal("失败状态下不应每帧重试")
	}
	fail = false
	s.retryLoaderVersions()
	waitUI(t, s, func() bool { return len(s.LoaderVersions) == 1 })
	if s.LoaderVersionsErr != "" || s.LoaderVersions[0].Version != "0.15.11" {
		t.Fatalf("加载器重试结果 = %+v err=%q", s.LoaderVersions, s.LoaderVersionsErr)
	}
	s.Download.VersionID = "1.21.1"
	s.ensureLoaderVersions()
	waitUI(t, s, func() bool { return calls == 3 && !s.LoaderVersionsLoading })
	if gotVersion != "1.21.1" {
		t.Fatalf("切换游戏版本后请求版本 = %q", gotVersion)
	}
}

func TestAnnouncementLoadsAndFallsBackToStatic(t *testing.T) {
	s := testState(PageLaunch)
	calls := 0
	s.Commands.FetchAnnouncement = func(ctx context.Context) (string, error) {
		calls++
		return "  server notice  ", nil
	}
	s.refreshLiveState()
	waitUI(t, s, func() bool { return calls == 1 && !s.announcementLoading })
	if s.Announcement != "server notice" || s.announcementText() != "server notice" {
		t.Fatalf("公告 = %q / %q", s.Announcement, s.announcementText())
	}
	if s.LastError != "" {
		t.Fatalf("拉取公告成功不应留下错误: %q", s.LastError)
	}

	s.Commands.FetchAnnouncement = func(ctx context.Context) (string, error) {
		calls++
		return "", errors.New("offline")
	}
	s.refreshAnnouncement()
	waitUI(t, s, func() bool { return calls == 2 && !s.announcementLoading })
	if s.Announcement != "" || s.announcementText() != s.tr(i18n.HomeAnnouncementBody) {
		t.Fatalf("拉取失败应回退静态文案: Announcement=%q text=%q", s.Announcement, s.announcementText())
	}
	if s.LastError != "" {
		t.Fatalf("后台公告失败不应显示全局错误: %q", s.LastError)
	}
}

func TestUpdateCheckStates(t *testing.T) {
	s := testState(PageSetupUpdate)
	calls := 0
	check := func(result UpdateView, err error) {
		s.Commands.CheckUpdate = func(ctx context.Context, channel string) (UpdateView, error) {
			calls++
			return result, err
		}
	}
	check(UpdateView{Available: true, Version: "0.3.0", URL: "https://example.com/dl"}, nil)
	s.checkUpdate()
	if !s.UpdateChecking {
		t.Fatal("检查进行中应标记 UpdateChecking")
	}
	waitUI(t, s, func() bool { return calls == 1 && !s.UpdateChecking })
	if !s.UpdateChecked || !s.Update.Available || s.Update.Version != "0.3.0" || s.UpdateCheckErr != "" {
		t.Fatalf("可用更新状态 = checked:%v update:%+v err:%q", s.UpdateChecked, s.Update, s.UpdateCheckErr)
	}

	check(UpdateView{}, nil)
	s.checkUpdate()
	waitUI(t, s, func() bool { return calls == 2 && !s.UpdateChecking })
	if !s.UpdateChecked || s.Update.Available || s.UpdateCheckErr != "" {
		t.Fatalf("无更新状态 = checked:%v update:%+v err:%q", s.UpdateChecked, s.Update, s.UpdateCheckErr)
	}

	check(UpdateView{}, errors.New("feed unavailable"))
	s.checkUpdate()
	waitUI(t, s, func() bool { return calls == 3 && !s.UpdateChecking })
	if s.UpdateCheckErr != "feed unavailable" {
		t.Fatalf("错误状态 = %q", s.UpdateCheckErr)
	}
}

func TestUpdateApplyStatesAndProgressEvents(t *testing.T) {
	s := testState(PageSetupUpdate)
	bus := event.NewBus()
	defer s.Subscribe(bus)()
	release := make(chan struct{})
	started := make(chan struct{})
	s.Commands.ApplyUpdate = func(ctx context.Context) error {
		close(started)
		<-release
		return nil
	}
	s.applyUpdate()
	if !s.UpdateApply.Active || s.UpdateApply.Stage != event.UpdateStageDownloading {
		t.Fatalf("开始应用状态 = %+v", s.UpdateApply)
	}
	<-started
	bus.Publish(event.TopicUpdateProgress, event.UpdateProgress{
		Version: "0.2.0", Stage: event.UpdateStageDownloading, Done: 5, Total: 10, SpeedBPS: 1024,
	})
	waitUI(t, s, func() bool { return s.UpdateApply.Done == 5 && s.UpdateApply.Total == 10 })
	if s.UpdateApply.SpeedBPS != 1024 || !s.UpdateApply.Active {
		t.Fatalf("下载进度 = %+v", s.UpdateApply)
	}
	bus.Publish(event.TopicUpdateProgress, event.UpdateProgress{Version: "0.2.0", Stage: event.UpdateStageVerifying})
	waitUI(t, s, func() bool { return s.UpdateApply.Stage == event.UpdateStageVerifying })
	bus.Publish(event.TopicUpdateProgress, event.UpdateProgress{Version: "0.2.0", Stage: event.UpdateStageInstalling})
	waitUI(t, s, func() bool { return s.UpdateApply.Stage == event.UpdateStageInstalling })
	close(release)
	waitUI(t, s, func() bool { return !s.UpdateApply.Active && s.UpdateApply.Ready })
	if s.UpdateApply.Err != "" || s.UpdateApply.Stage != "" {
		t.Fatalf("就绪状态 = %+v", s.UpdateApply)
	}
	s.applyUpdate()
	if !s.UpdateApply.Ready {
		t.Fatalf("已就绪后不应再次应用: %+v", s.UpdateApply)
	}
}

func TestUpdateApplyFailureAllowsRetry(t *testing.T) {
	s := testState(PageSetupUpdate)
	var calls atomic.Int32
	var fail atomic.Bool
	fail.Store(true)
	s.Commands.ApplyUpdate = func(ctx context.Context) error {
		calls.Add(1)
		if fail.Load() {
			return errors.New("checksum mismatch")
		}
		return nil
	}
	s.applyUpdate()
	waitUI(t, s, func() bool { return calls.Load() == 1 && !s.UpdateApply.Active })
	if s.UpdateApply.Ready || s.UpdateApply.Err != "checksum mismatch" || !s.Update.Available {
		t.Fatalf("失败状态 = %+v update=%+v", s.UpdateApply, s.Update)
	}
	fail.Store(false)
	s.applyUpdate()
	waitUI(t, s, func() bool { return calls.Load() == 2 && !s.UpdateApply.Active && s.UpdateApply.Ready })
	if s.UpdateApply.Err != "" {
		t.Fatalf("重试成功后错误应清空: %+v", s.UpdateApply)
	}
}

func TestUpdateApplyButtonAndOpenDownload(t *testing.T) {
	s := testState(PageSetupUpdate)
	var opened string
	s.Commands.OpenURL = func(_ context.Context, url string) error { opened = url; return nil }
	if err := ui.NewTester(s.View, 850, 500).Click(s.tr(i18n.SetupUpdateOpenDownload)); err != nil {
		t.Fatalf("点击打开下载页失败: %v", err)
	}
	if opened != s.Update.URL {
		t.Fatalf("openURL = %q, want %q", opened, s.Update.URL)
	}
	release := make(chan struct{})
	s.Commands.ApplyUpdate = func(ctx context.Context) error { <-release; return nil }
	if err := ui.NewTester(s.View, 850, 500).Click(s.tr(i18n.SetupUpdateInstall)); err != nil {
		t.Fatalf("点击安装更新失败: %v", err)
	}
	if !s.UpdateApply.Active {
		t.Fatalf("点击安装后应进入下载状态: %+v", s.UpdateApply)
	}
	close(release)
	waitUI(t, s, func() bool { return !s.UpdateApply.Active && s.UpdateApply.Ready })
}

func TestAccountSkinLoadAndUpload(t *testing.T) {
	s := testState(PageAccounts)
	s.Accounts = []AccountView{{ID: "acc-1", Method: "microsoft", Username: "Steve", UUID: "uuid-1"}}
	gets := 0
	s.Commands.GetAccountSkin = func(ctx context.Context, id string) (AccountSkinView, error) {
		gets++
		return AccountSkinView{PlayerName: "Steve", UUID: "uuid-1", TextureURL: "https://textures.example/skin.png", Model: "slim"}, nil
	}
	s.loadAccountSkin("acc-1")
	waitUI(t, s, func() bool { return gets == 1 && !s.skinLoading })
	if s.skinFor != "acc-1" || s.AccountSkin.Model != "slim" || s.AccountSkinDraft.Model != "slim" {
		t.Fatalf("皮肤加载状态 = for:%q skin:%+v draft:%+v", s.skinFor, s.AccountSkin, s.AccountSkinDraft)
	}
	s.Commands.SelectPNGFile = func(ctx context.Context) (string, error) { return "/tmp/skin.png", nil }
	var gotID, gotPath, gotModel string
	uploads := 0
	s.Commands.UploadAccountSkin = func(ctx context.Context, id, path, model string) error {
		uploads++
		gotID, gotPath, gotModel = id, path, model
		return nil
	}
	s.uploadAccountSkin("acc-1")
	waitUI(t, s, func() bool { return uploads == 1 && gets == 2 && !s.skinUploading && !s.skinLoading })
	if gotID != "acc-1" || gotPath != "/tmp/skin.png" || gotModel != "slim" {
		t.Fatalf("上传参数 = %q/%q/%q", gotID, gotPath, gotModel)
	}
	if s.LastError != "" {
		t.Fatalf("上传后刷新失败: %q", s.LastError)
	}
}

func TestTaskCancelAndRetryCommands(t *testing.T) {
	s := NewState(i18n.LangChinese)
	var canceled, retried atomic.Int64
	s.Commands.CancelTask = func(_ context.Context, id int64) error {
		canceled.Store(id)
		return nil
	}
	s.Commands.RetryTask = func(_ context.Context, id int64) error {
		retried.Store(id)
		return nil
	}
	s.cancelTask(7)
	if canceled.Load() != 7 || s.LastError != "" {
		t.Fatalf("取消调用 = %d, LastError = %q", canceled.Load(), s.LastError)
	}
	s.retryTask(9)
	waitUI(t, s, func() bool { return retried.Load() == 9 })
	if s.LastError != "" {
		t.Fatalf("重试后 LastError = %q", s.LastError)
	}
}
func TestTaskCanceledStatusLabel(t *testing.T) {
	s := NewState(i18n.LangChinese)
	if got, want := s.taskStatusLabel("canceled"), s.Tr.T(i18n.TaskStatusCanceled); got != want {
		t.Fatalf("taskStatusLabel(canceled) = %q, want %q", got, want)
	}
}
