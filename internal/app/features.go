package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/mc/auth"
	"github.com/NoelOrin/kusa/internal/mc/comp"
	"github.com/NoelOrin/kusa/internal/mc/instance"
	modmeta "github.com/NoelOrin/kusa/internal/mc/instance/mods"
	"github.com/NoelOrin/kusa/internal/mc/java"
	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/mc/saves"
	"github.com/NoelOrin/kusa/internal/net"
	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/ui"
)

// taskTracker 记录后台任务列表，供任务/速度页展示；只在 app 内写，UI 每帧读取快照。
type taskTracker struct {
	mu      sync.Mutex
	nextID  int64
	tasks   []ui.TaskView
	cancels map[int64]context.CancelFunc
	retries map[int64]func(context.Context) error
}

func newTaskTracker() *taskTracker {
	return &taskTracker{
		tasks:   make([]ui.TaskView, 0, 16),
		cancels: make(map[int64]context.CancelFunc),
		retries: make(map[int64]func(context.Context) error),
	}
}

// Begin 新建一个运行中的任务并返回 ID；cancel 与 retry 分别供取消和重试使用。
func (t *taskTracker) Begin(name, kind string, cancel context.CancelFunc, retry func(context.Context) error) int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.nextID++
	id := t.nextID
	t.tasks = append(t.tasks, ui.TaskView{
		ID: id, Name: name, Kind: kind, Status: "running", Step: "准备中",
	})
	if cancel != nil {
		t.cancels[id] = cancel
	}
	if retry != nil {
		t.retries[id] = retry
	}
	if len(t.tasks) > 60 {
		for _, old := range t.tasks[:len(t.tasks)-60] {
			delete(t.cancels, old.ID)
			delete(t.retries, old.ID)
		}
		t.tasks = append([]ui.TaskView(nil), t.tasks[len(t.tasks)-60:]...)
	}
	return id
}

// Update 更新任务进度。
func (t *taskTracker) Update(id int64, step string, done, total int64, speed float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := range t.tasks {
		if t.tasks[i].ID == id {
			if step != "" {
				t.tasks[i].Step = step
			}
			t.tasks[i].Done = done
			t.tasks[i].Total = total
			t.tasks[i].SpeedBPS = speed
			return
		}
	}
}

// Finish 把任务标记为完成、失败或已取消，并释放取消句柄。
func (t *taskTracker) Finish(id int64, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := range t.tasks {
		if t.tasks[i].ID == id {
			if cancel, ok := t.cancels[id]; ok {
				cancel()
				delete(t.cancels, id)
			}
			switch {
			case errors.Is(err, context.Canceled):
				t.tasks[i].Status = "canceled"
				t.tasks[i].Err = err.Error()
			case err != nil:
				t.tasks[i].Status = "failed"
				t.tasks[i].Err = err.Error()
			default:
				t.tasks[i].Status = "done"
				delete(t.retries, id)
				if t.tasks[i].Total > 0 {
					t.tasks[i].Done = t.tasks[i].Total
				}
			}
			return
		}
	}
}

// snapshot 返回任务副本与运行中数量。
func (t *taskTracker) snapshot() ([]ui.TaskView, int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := append([]ui.TaskView(nil), t.tasks...)
	active := 0
	for i, task := range out {
		if task.Status == "running" {
			active++
			if _, ok := t.cancels[task.ID]; ok {
				out[i].CanCancel = true
			}
		}
		if task.Status == "failed" || task.Status == "canceled" {
			if _, ok := t.retries[task.ID]; ok {
				out[i].CanRetry = true
			}
		}
	}
	return out, active
}

// Cancel 取消指定任务并返回是否存在可取消的句柄。
func (t *taskTracker) Cancel(id int64) bool {
	t.mu.Lock()
	cancel, ok := t.cancels[id]
	if ok {
		delete(t.cancels, id)
	}
	t.mu.Unlock()
	if !ok {
		return false
	}
	cancel()
	return true
}

// Retry 取出失败或已取消任务的重试闭包；取走后该任务不再可重试，避免重复触发。
func (t *taskTracker) Retry(id int64) (func(context.Context) error, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := range t.tasks {
		if t.tasks[i].ID != id {
			continue
		}
		if t.tasks[i].Status != "failed" && t.tasks[i].Status != "canceled" {
			return nil, false
		}
		retry, ok := t.retries[id]
		if ok {
			delete(t.retries, id)
		}
		return retry, ok
	}
	return nil, false
}

// beginTask 是 app 内登记任务的入口，返回任务 ID 与可取消的上下文。
func (a *App) beginTask(ctx context.Context, name, kind string, retry func(context.Context) error) (int64, context.Context) {
	if a.tasks == nil {
		a.tasks = newTaskTracker()
	}
	parent := a.baseCtx
	if parent == nil || (ctx != nil && ctx.Done() != nil) {
		parent = ctx
	}
	if parent == nil {
		parent = context.Background()
	}
	taskCtx, cancel := context.WithCancel(parent)
	return a.tasks.Begin(name, kind, cancel, retry), taskCtx
}

// cmdSnapshotTasks 返回任务与下载速度快照。
func (a *App) cmdSnapshotTasks() ui.TaskSnapshotView {
	if a.tasks == nil {
		return ui.TaskSnapshotView{}
	}
	tasks, active := a.tasks.snapshot()
	snap := ui.TaskSnapshotView{Tasks: tasks, Active: active}
	if a.downloader != nil {
		snap.SpeedBPS = a.downloader.Speed()
		snap.ActiveConnections = a.downloader.ActiveConnections()
	}
	return snap
}

// cmdCancelTask 取消指定后台任务。
func (a *App) cmdCancelTask(_ context.Context, id int64) error {
	if a.tasks == nil || !a.tasks.Cancel(id) {
		return fmt.Errorf("app: 任务 %d 当前无法取消", id)
	}
	return nil
}

// cmdRetryTask 重试指定失败或已取消的后台任务。
func (a *App) cmdRetryTask(ctx context.Context, id int64) error {
	if a.tasks == nil {
		return fmt.Errorf("app: 任务 %d 当前无法重试", id)
	}
	retry, ok := a.tasks.Retry(id)
	if !ok {
		return fmt.Errorf("app: 任务 %d 当前无法重试", id)
	}
	return retry(ctx)
}

// cmdSearchComp 检索资源项目。
func (a *App) cmdSearchComp(ctx context.Context, q ui.CompQuery) ([]ui.CompProjectView, int, error) {
	if a.comp == nil {
		return nil, 0, fmt.Errorf("app: 尚未启动")
	}
	src := comp.Source(q.Source)
	if !src.Valid() {
		return nil, 0, fmt.Errorf("app: 未知资源源 %q", q.Source)
	}
	projectType := comp.ProjectType(q.ProjectType)
	if !projectType.Valid() {
		return nil, 0, fmt.Errorf("app: 该资源类型暂不支持检索: %q", q.ProjectType)
	}
	result, err := a.comp.Search(ctx, comp.Query{
		Source: src, Search: q.Search, ProjectType: projectType,
		GameVersion: q.GameVersion, Loader: q.Loader, Categories: q.Categories, Sort: q.Sort,
		Page: q.Page, PageSize: q.PageSize,
	})
	if err != nil {
		return nil, 0, err
	}
	favorite := map[string]bool{}
	if favs, ferr := a.comp.Favorites(ctx); ferr == nil {
		for _, f := range favs {
			favorite[string(f.Source)+"/"+f.ProjectID] = true
		}
	}
	views := make([]ui.CompProjectView, 0, len(result.Projects))
	for _, p := range result.Projects {
		views = append(views, compProjectView(p, favorite[string(p.Source)+"/"+p.ID]))
	}
	return views, result.Total, nil
}

// compProjectView 把项目模型转成 UI 只读视图。
func compProjectView(p comp.Project, favorite bool) ui.CompProjectView {
	return ui.CompProjectView{
		Source: string(p.Source), ID: p.ID, ProjectType: string(p.Type), Slug: p.Slug, Title: p.Title,
		Summary: p.Summary, IconURL: p.IconURL, Categories: p.Categories,
		Downloads: p.Downloads, UpdatedAt: p.UpdatedAt.Unix(), Favorite: favorite,
	}
}

// cmdCompFiles 返回项目文件列表。
func (a *App) cmdCompFiles(ctx context.Context, source, projectID string) ([]ui.CompFileView, error) {
	if a.comp == nil {
		return nil, fmt.Errorf("app: 尚未启动")
	}
	src := comp.Source(source)
	if !src.Valid() {
		return nil, fmt.Errorf("app: 未知资源源 %q", source)
	}
	files, err := a.comp.Files(ctx, src, projectID, comp.FileFilter{})
	if err != nil {
		return nil, err
	}
	views := make([]ui.CompFileView, 0, len(files))
	for _, f := range files {
		views = append(views, ui.CompFileView{
			Source: string(f.Source), ID: f.ID, Name: f.Name, Version: f.Version,
			ReleaseType:  releaseTypeLabel(f.ReleaseType),
			GameVersions: f.GameVersions, Loaders: f.Loaders, Size: f.Size,
			PublishedAt: f.PublishedAt.Unix(),
		})
	}
	return views, nil
}

// cmdCompFavorites 返回收藏项目详情。
func (a *App) cmdCompFavorites(ctx context.Context) ([]ui.CompProjectView, error) {
	if a.comp == nil {
		return nil, fmt.Errorf("app: 尚未启动")
	}
	favs, err := a.comp.Favorites(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]ui.CompProjectView, 0, len(favs))
	var firstErr error
	for _, f := range favs {
		p, perr := a.comp.Project(ctx, f.Source, f.ProjectID)
		if perr != nil {
			if firstErr == nil {
				firstErr = perr
			}
			continue
		}
		view := compProjectView(p, true)
		view.Group = f.Group
		views = append(views, view)
	}
	if len(views) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return views, nil
}

// cmdToggleCompFavorite 添加或取消收藏。
func (a *App) cmdToggleCompFavorite(ctx context.Context, source, projectID, title, summary string, on bool) error {
	if a.comp == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	return a.comp.ToggleFavorite(ctx, comp.Source(source), projectID, on)
}

// findCompFileBySource 在指定资源站按文件 ID 查找目标文件。
func findCompFileBySource(ctx context.Context, client *comp.Client, src comp.Source, projectID, fileID string) (comp.File, error) {
	files, err := client.Files(ctx, src, projectID, comp.FileFilter{})
	if err != nil {
		return comp.File{}, fmt.Errorf("app: 获取资源项目 %s 文件失败: %w", projectID, err)
	}
	for _, f := range files {
		if fileID == "" || f.ID == fileID {
			return f, nil
		}
	}
	return comp.File{}, fmt.Errorf("app: 资源项目 %s 未找到文件 %s", projectID, fileID)
}

// cmdInstallComp 下载资源项目文件（含必需依赖）到实例目录；整合包下载后自动导入。
func (a *App) cmdInstallComp(ctx context.Context, source, projectType, projectID, fileID, instanceName, gameVersion, loader string) error {
	if a.comp == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	src := comp.Source(source)
	if !src.Valid() {
		return fmt.Errorf("app: 未知资源源 %q", source)
	}
	pt := comp.ProjectType(projectType)
	if !pt.Valid() {
		return fmt.Errorf("app: 该资源类型暂不支持安装: %q", projectType)
	}
	if fileID == "" {
		return fmt.Errorf("app: 缺少资源文件 ID")
	}
	file, err := findCompFileBySource(ctx, a.comp, src, projectID, fileID)
	if err != nil {
		return err
	}
	task, taskCtx := a.beginTask(ctx, "下载 "+file.Name, "comp", func(rctx context.Context) error {
		return a.cmdInstallComp(rctx, source, projectType, projectID, fileID, instanceName, gameVersion, loader)
	})

	if pt == comp.Modpack {
		dest := filepath.Join(a.CacheDir, "downloads", file.Name)
		err = a.downloader.Download(taskCtx, net.Task{
			URL: file.URL, SHA1: file.SHA1, Size: file.Size, Dest: dest,
			OnProgress: func(p net.Progress) {
				a.tasks.Update(task, "", p.BytesDone, p.BytesTotal, float64(p.Speed))
			},
		})
		if err != nil {
			a.tasks.Finish(task, err)
			return fmt.Errorf("app: 下载整合包失败: %w", err)
		}
		a.tasks.Update(task, "导入整合包", file.Size, file.Size, 0)
		err = a.cmdImportModpack(taskCtx, dest)
		a.tasks.Finish(task, err)
		return err
	}

	if strings.TrimSpace(instanceName) == "" {
		err = fmt.Errorf("app: 下载资源需要指定实例")
		a.tasks.Finish(task, err)
		return err
	}
	inst, err := a.instances.Get(taskCtx, instanceName)
	if err != nil {
		a.tasks.Finish(task, err)
		return err
	}
	dir, err := a.instances.Dir(inst.Name)
	if err != nil {
		a.tasks.Finish(task, err)
		return err
	}
	layout := instance.LayoutFor(dir, inst)
	if pt == comp.World {
		dest := filepath.Join(a.CacheDir, "downloads", file.Name)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			a.tasks.Finish(task, err)
			return fmt.Errorf("app: 创建世界下载目录失败: %w", err)
		}
		err = a.downloader.Download(taskCtx, net.Task{
			URL: file.URL, SHA1: file.SHA1, Size: file.Size, Dest: dest,
			OnProgress: func(p net.Progress) {
				a.tasks.Update(task, "", p.BytesDone, p.BytesTotal, float64(p.Speed))
			},
		})
		if err != nil {
			a.tasks.Finish(task, err)
			return fmt.Errorf("app: 下载世界失败: %w", err)
		}
		a.tasks.Update(task, "导入世界", file.Size, file.Size, 0)
		err = a.cmdImportSave(taskCtx, instanceName, dest)
		a.tasks.Finish(task, err)
		return err
	}
	destDir := layout.ModsDir
	switch pt {
	case comp.ResourcePack:
		destDir = filepath.Join(layout.GameDir, "resourcepacks")
	case comp.Shader:
		destDir = filepath.Join(layout.GameDir, "shaderpacks")
	case comp.DataPack:
		destDir = filepath.Join(layout.GameDir, "datapacks")
	}
	var plan comp.InstallPlan
	if a.configSnapshot().Manage.AutoInstallDeps {
		plan, err = a.comp.ResolveDependencies(taskCtx, file, comp.DepOptions{
			GameVersion: gameVersion, Loader: loader,
		})
		if err != nil {
			a.tasks.Finish(task, err)
			return err
		}
	} else {
		plan = comp.InstallPlan{Files: []comp.File{file}}
	}
	var mu sync.Mutex
	_, err = a.comp.Download(taskCtx, plan, destDir, func(p net.Progress) {
		mu.Lock()
		defer mu.Unlock()
		a.tasks.Update(task, "", p.BytesDone, p.BytesTotal, float64(p.Speed))
		if a.Bus != nil {
			a.Bus.Publish(event.TopicDownloadProgress, event.DownloadProgress{
				Name: file.Name, Source: string(src), Done: p.BytesDone, Total: p.BytesTotal, SpeedBPS: float64(p.Speed),
			})
		}
	})
	a.tasks.Finish(task, err)
	if err != nil {
		return fmt.Errorf("app: 下载资源文件失败: %w", err)
	}
	return nil
}

// cmdListAccounts 返回账号列表与活跃账号 ID。
func (a *App) cmdListAccounts(ctx context.Context) ([]ui.AccountView, string, error) {
	if a.auth == nil {
		return nil, "", nil
	}
	accounts, err := a.auth.Accounts(ctx)
	if err != nil {
		return nil, "", err
	}
	active := ""
	if a.auth.Meta != nil {
		if id, err := a.auth.Meta.ActiveID(ctx); err == nil {
			active = id
		}
	}
	views := make([]ui.AccountView, 0, len(accounts))
	for _, acc := range accounts {
		views = append(views, ui.AccountView{
			ID: acc.ID, Method: string(acc.Method), Username: acc.Username,
			UUID: acc.UUID, Server: acc.Server,
		})
	}
	return views, active, nil
}

// cmdLoginAccount 登录账号并设为活跃账号。
func (a *App) cmdLoginAccount(ctx context.Context, method, username, password, server string) (ui.AccountView, error) {
	if a.auth == nil {
		return ui.AccountView{}, fmt.Errorf("app: 尚未启动")
	}
	m := auth.Method(method)
	req := auth.LoginRequest{Username: username, Password: password, Server: server}
	req.Prompt = func(raw string) error {
		return a.Platform.OpenURL(ctx, raw)
	}
	id, err := a.auth.Login(ctx, m, req)
	if err != nil {
		return ui.AccountView{}, err
	}
	if err := a.auth.SetActive(ctx, id.Account.ID); err != nil {
		return ui.AccountView{}, err
	}
	return ui.AccountView{
		ID: id.Account.ID, Method: string(id.Account.Method), Username: id.Account.Username,
		UUID: id.Account.UUID, Server: id.Account.Server,
	}, nil
}

// cmdSetActiveAccount 切换活跃账号。
func (a *App) cmdSetActiveAccount(ctx context.Context, id string) error {
	if a.auth == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	return a.auth.SetActive(ctx, id)
}

// cmdLogoutAccount 注销账号。
func (a *App) cmdLogoutAccount(ctx context.Context, id string) error {
	if a.auth == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	return a.auth.Logout(ctx, id)
}

// cmdGetAccountSkin 查询指定账号的当前皮肤信息。
func (a *App) cmdGetAccountSkin(ctx context.Context, id string) (ui.AccountSkinView, error) {
	if a.auth == nil {
		return ui.AccountSkinView{}, fmt.Errorf("app: 尚未启动")
	}
	if strings.TrimSpace(id) == "" {
		return ui.AccountSkinView{}, fmt.Errorf("app: 账号 ID 不能为空")
	}
	skin, err := a.auth.Skin(ctx, id)
	if err != nil {
		return ui.AccountSkinView{}, err
	}
	return ui.AccountSkinView{
		PlayerName: skin.PlayerName, UUID: skin.UUID, TextureURL: skin.TextureURL, Model: skin.Model,
	}, nil
}

// maxSkinFileSize 是本地皮肤 PNG 的大小上限。
const maxSkinFileSize = 4 << 20

// cmdUploadAccountSkin 读取本地 PNG 并上传为指定账号的皮肤。
func (a *App) cmdUploadAccountSkin(ctx context.Context, id, path, model string) error {
	if a.auth == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("app: 账号 ID 不能为空")
	}
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("app: 皮肤文件路径不能为空")
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("app: 读取皮肤文件失败: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("app: 皮肤文件不是普通文件: %s", path)
	}
	if info.Size() > maxSkinFileSize {
		return fmt.Errorf("app: 皮肤文件过大（上限 %d MB）", maxSkinFileSize>>20)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("app: 读取皮肤文件失败: %w", err)
	}
	return a.auth.SetSkin(ctx, id, data, model)
}

// cmdGetInstanceMods 扫描实例 mods 目录并返回 mod 列表。
func (a *App) cmdGetInstanceMods(ctx context.Context, name string) ([]ui.ModView, error) {
	layout, err := a.instances.Layout(name)
	if err != nil {
		return nil, err
	}
	mods, errs, err := modmeta.ScanDir(ctx, layout.ModsDir)
	if err != nil {
		return nil, err
	}
	if len(mods) == 0 && len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	views := make([]ui.ModView, 0, len(mods))
	for _, m := range mods {
		displayName := m.Name
		if displayName == "" {
			displayName = m.FileName
		}
		views = append(views, ui.ModView{
			FileName: m.FileName, Name: displayName, Version: m.Version, ModID: m.ModID, Enabled: !m.Disabled,
		})
	}
	return views, nil
}

// cmdSetModEnabled 启用或禁用实例 mod。
func (a *App) cmdSetModEnabled(ctx context.Context, name, fileName string, enabled bool) error {
	if fileName == "" || filepath.Base(fileName) != fileName {
		return fmt.Errorf("app: mod 文件名非法: %q", fileName)
	}
	layout, err := a.instances.Layout(name)
	if err != nil {
		return err
	}
	_, err = modmeta.SetEnabled(ctx, filepath.Join(layout.ModsDir, fileName), enabled)
	return err
}

// cmdSaveInstance 保存实例设置并刷新快照。
func (a *App) cmdSaveInstance(ctx context.Context, s ui.InstanceSettingsView) error {
	inst, err := a.instances.Get(ctx, s.Name)
	if err != nil {
		return err
	}
	if strings.TrimSpace(s.VersionID) != "" {
		inst.VersionID = strings.TrimSpace(s.VersionID)
	}
	inst.Isolated = s.Isolated
	mode := s.MemoryMode
	if mode == "" {
		if s.MemoryMB > 0 {
			mode = memory.InstanceCustom
		} else {
			mode = memory.InstanceFollow
		}
	}
	inst.MemoryMode = mode
	inst.MemoryMB = s.MemoryMB
	inst.JavaPath = strings.TrimSpace(s.JavaPath)
	inst.GPUPreference = platform.GPUPref(strings.TrimSpace(s.GPUPreference))
	inst.ExtraJVM = strings.Fields(s.ExtraJVM)
	inst.ExtraGame = strings.Fields(s.ExtraGame)
	inst.WindowWidth = s.WindowWidth
	inst.WindowHeight = s.WindowHeight
	inst.AutoJoinServer = strings.TrimSpace(s.AutoJoinServer)
	inst.MemoryInitialMB = s.MemoryInitialMB
	inst.LockMemory = triStateBool(s.LockMemory)
	inst.CustomInfo = strings.TrimSpace(s.CustomInfo)
	inst.PreLaunchCommand = strings.TrimSpace(s.PreLaunchCommand)
	inst.PreLaunchWait = triStateBool(s.PreLaunchWait)
	inst.ProcessPriority = strings.TrimSpace(s.ProcessPriority)
	inst.IPStack = strings.TrimSpace(s.IPStack)
	inst.WindowTitle = strings.TrimSpace(s.WindowTitle)
	inst.DisableCrashAnalysis = triStateBool(s.DisableCrashAnalysis)
	switch s.Fullscreen {
	case ui.FullscreenOn:
		v := true
		inst.Fullscreen = &v
	case ui.FullscreenOff:
		v := false
		inst.Fullscreen = &v
	default:
		inst.Fullscreen = nil
	}
	if err := a.instances.Save(ctx, inst); err != nil {
		return err
	}
	a.refreshInstances(ctx)
	return nil
}

// triStateBool 把界面三态（空=继承 / on / off）转成实例覆盖指针。
func triStateBool(raw string) *bool {
	switch raw {
	case ui.FullscreenOn:
		v := true
		return &v
	case ui.FullscreenOff:
		v := false
		return &v
	default:
		return nil
	}
}

// cmdRenameInstance 重命名实例并刷新快照。
func (a *App) cmdRenameInstance(ctx context.Context, from, to string) error {
	if _, err := a.instances.Rename(ctx, from, to); err != nil {
		return err
	}
	a.refreshInstances(ctx)
	return nil
}

// cmdDeleteInstance 删除实例并刷新快照。
func (a *App) cmdDeleteInstance(ctx context.Context, name string) error {
	if err := a.instances.Delete(ctx, name); err != nil {
		return err
	}
	a.refreshInstances(ctx)
	return nil
}

// cmdTrashInstance 把实例目录移到回收站并刷新快照；平台不支持时返回包装后的 ErrUnsupported。
func (a *App) cmdTrashInstance(ctx context.Context, name string) error {
	if err := a.instances.Trash(ctx, name, a.Platform.MoveToTrash); err != nil {
		return err
	}
	a.refreshInstances(ctx)
	return nil
}

// cmdExportInstance 导出实例 zip 并登记任务进度。
func (a *App) cmdExportInstance(ctx context.Context, name, dest string) error {
	task, taskCtx := a.beginTask(ctx, "导出 "+name, "export", func(rctx context.Context) error {
		return a.cmdExportInstance(rctx, name, dest)
	})
	opts := instance.ExportOptions{IncludeSaves: true, IncludeMods: true, IncludeConfigs: true}
	err := a.instances.Export(taskCtx, name, dest, opts, func(p instance.ExportProgress) {
		a.tasks.Update(task, p.Current, int64(p.Done), int64(p.Total), 0)
	})
	a.tasks.Finish(task, err)
	return err
}

// cmdListSaves 扫描实例存档目录。
func (a *App) cmdListSaves(ctx context.Context, name string) ([]ui.SaveView, error) {
	layout, err := a.instances.Layout(name)
	if err != nil {
		return nil, err
	}
	items, err := saves.Scan(ctx, layout.SavesDir)
	if err != nil && !errors.Is(err, saves.ErrNotFound) {
		return nil, err
	}
	views := make([]ui.SaveView, 0, len(items))
	for _, item := range items {
		views = append(views, ui.SaveView{
			ID: item.ID, Name: item.Name, Dir: item.Dir, VersionName: item.VersionName,
			GameMode: saveGameMode(item.GameMode), LastPlayed: item.LastPlayed, SizeBytes: item.SizeBytes,
		})
	}
	return views, nil
}

// saveGameMode 把存档游戏模式转成稳定的标识串。
func saveGameMode(m saves.GameMode) string {
	switch m {
	case saves.GameModeCreative:
		return "creative"
	case saves.GameModeAdventure:
		return "adventure"
	case saves.GameModeSpectator:
		return "spectator"
	default:
		return "survival"
	}
}

// cmdImportSave 从目录或 zip 导入存档到实例。
func (a *App) cmdImportSave(ctx context.Context, name, path string) error {
	layout, err := a.instances.Layout(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(layout.SavesDir, 0o755); err != nil {
		return fmt.Errorf("app: 创建存档目录失败: %w", err)
	}
	_, err = saves.Import(ctx, path, layout.SavesDir)
	return err
}

// cmdListJava 探测本机 Java 运行时。
func (a *App) cmdListJava(ctx context.Context) ([]ui.JavaView, error) {
	scanner := java.Scanner{Sources: java.NewDefaultSources(a.Platform)}
	res, err := scanner.Scan(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]ui.JavaView, 0, len(res.Runtimes))
	for _, rt := range res.Runtimes {
		views = append(views, ui.JavaView{Path: rt.Path, Version: rt.Version, Vendor: rt.Vendor, Major: rt.MajorVersion})
	}
	return views, nil
}

// cmdInstallJava 从 Adoptium 下载并安装指定主版本的 Java。
func (a *App) cmdInstallJava(ctx context.Context, major int) (ui.JavaView, error) {
	plan, err := java.ResolveDownload(ctx, java.DownloadSpec{Major: major})
	if err != nil {
		return ui.JavaView{}, err
	}
	plan.DestDir = filepath.Join(a.DataDir, "cache", "java", filepath.Base(plan.DestDir))
	archive := filepath.Join(a.CacheDir, "java", archiveFileName(plan.ArchiveURL))
	task, taskCtx := a.beginTask(ctx, fmt.Sprintf("下载 Java %d", major), "java", func(rctx context.Context) error {
		_, retryErr := a.cmdInstallJava(rctx, major)
		return retryErr
	})
	err = a.downloader.Download(taskCtx, net.Task{
		URL: plan.ArchiveURL, Size: plan.Size, Dest: archive,
		OnProgress: func(p net.Progress) {
			a.tasks.Update(task, "", p.BytesDone, p.BytesTotal, float64(p.Speed))
		},
	})
	if err == nil && plan.SHA256 != "" {
		err = verifySHA256File(archive, plan.SHA256)
	}
	if err != nil {
		a.tasks.Finish(task, err)
		return ui.JavaView{}, fmt.Errorf("app: 下载 Java %d 失败: %w", major, err)
	}
	a.tasks.Update(task, "解压 Java", plan.Size, plan.Size, 0)
	rt, err := java.InstallArchive(taskCtx, archive, plan.DestDir, plan.HomeSubdir, func(p java.DownloadProgress) {
		a.tasks.Update(task, "解压 Java", p.Done, p.Total, 0)
	})
	a.tasks.Finish(task, err)
	if err != nil {
		return ui.JavaView{}, err
	}
	_ = os.Remove(archive)
	return ui.JavaView{Path: rt.Path, Version: rt.Version, Vendor: rt.Vendor, Major: rt.MajorVersion}, nil
}

// archiveFileName 从下载地址取归档文件名并去掉查询串。
func archiveFileName(raw string) string {
	name := filepath.Base(strings.SplitN(raw, "?", 2)[0])
	if name == "" || name == "." || name == "/" {
		name = "java-archive.tar.gz"
	}
	return name
}

// verifySHA256File 校验文件 SHA-256。
func verifySHA256File(path, want string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, want) {
		return fmt.Errorf("app: 文件校验和不匹配: got %s want %s", got, want)
	}
	return nil
}
