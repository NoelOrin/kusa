package comp

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/net"
	"github.com/NoelOrin/kusa/internal/net/queue"
	"github.com/NoelOrin/kusa/internal/net/sources"
)

// Client 是资源项目域的门面：检索、详情、文件、依赖、收藏与下载编排。
type Client struct {
	cfg        config.Launcher
	keys       KeyProvider
	store      Store
	downloader *net.Downloader
	api        *APIClient
	now        func() time.Time
}

// Options 是构造 Client 的依赖注入项。
type Options struct {
	Config     config.Launcher
	Keys       KeyProvider
	Store      Store
	Downloader *net.Downloader
	// API 覆盖元数据 API 客户端，便于测试注入自定义基址；为空使用默认地址。
	API *APIClient
}

// New 构造 Client；Store 必填，Downloader 为空时按配置并发数创建 net 下载器。
func New(opts Options) (*Client, error) {
	if opts.Store == nil {
		return nil, fmt.Errorf("comp: 缺少元数据 Store: %w", ErrInvalid)
	}
	dl := opts.Downloader
	if dl == nil {
		dl = net.New(opts.Config.MaxConcurrentDownloads)
		dl.PreferMojang = opts.Config.PreferMojang
	}
	api := opts.API
	if api == nil {
		api = NewAPIClient(defaultAPITimeout)
	}
	return &Client{
		cfg:        opts.Config,
		keys:       opts.Keys,
		store:      opts.Store,
		downloader: dl,
		api:        api,
		now:        time.Now,
	}, nil
}

// normalizeQuery 校验并补齐分页与排序默认值。
func normalizeQuery(q Query) (Query, error) {
	if !q.Source.Valid() {
		return Query{}, fmt.Errorf("comp: 未知资源源 %q: %w", q.Source, ErrInvalid)
	}
	if q.ProjectType != "" && !q.ProjectType.Valid() {
		return Query{}, fmt.Errorf("comp: 未知项目类型 %q: %w", q.ProjectType, ErrInvalid)
	}
	if q.Page < 0 || q.PageSize < 0 {
		return Query{}, fmt.Errorf("comp: 页码与页大小不能为负: %w", ErrInvalid)
	}
	if q.Page == 0 {
		q.Page = 1
	}
	if q.PageSize == 0 {
		q.PageSize = 20
	}
	if q.PageSize > 100 {
		return Query{}, fmt.Errorf("comp: 页大小 %d 超过上限 100: %w", q.PageSize, ErrInvalid)
	}
	if q.Sort == "" {
		q.Sort = "relevance"
	}
	if q.Loader != "" {
		q.Loader = strings.ToLower(q.Loader)
	}
	return q, nil
}

// Search 按统一条件检索指定资源站，并将结果写入项目缓存。
func (c *Client) Search(ctx context.Context, q Query) (SearchResult, error) {
	normalized, err := normalizeQuery(q)
	if err != nil {
		return SearchResult{}, err
	}
	switch normalized.Source {
	case Modrinth:
		return c.searchModrinth(ctx, normalized)
	case CurseForge:
		return c.searchCurseForge(ctx, normalized)
	}
	return SearchResult{}, fmt.Errorf("comp: 未知资源源 %q: %w", normalized.Source, ErrInvalid)
}

// Project 获取项目详情，优先命中 Store 缓存，未命中拉取后写回缓存。
func (c *Client) Project(ctx context.Context, s Source, id string) (Project, error) {
	if !s.Valid() {
		return Project{}, fmt.Errorf("comp: 未知资源源 %q: %w", s, ErrInvalid)
	}
	if id == "" {
		return Project{}, fmt.Errorf("comp: 项目 id 不能为空: %w", ErrInvalid)
	}
	if p, ok, err := c.store.GetProject(ctx, s, id); err != nil {
		return Project{}, fmt.Errorf("comp: 读取项目缓存失败: %w", err)
	} else if ok {
		return p, nil
	}
	var (
		p   Project
		err error
	)
	switch s {
	case Modrinth:
		p, err = c.projectModrinth(ctx, id)
	case CurseForge:
		p, err = c.projectCurseForge(ctx, id)
	}
	if err != nil {
		return Project{}, err
	}
	if err := c.store.PutProject(ctx, p); err != nil {
		return Project{}, fmt.Errorf("comp: 写入项目缓存失败: %w", err)
	}
	return p, nil
}

// Files 获取项目文件并按条件过滤；完整文件列表会写入缓存。
func (c *Client) Files(ctx context.Context, s Source, id string, filter FileFilter) ([]File, error) {
	if !s.Valid() {
		return nil, fmt.Errorf("comp: 未知资源源 %q: %w", s, ErrInvalid)
	}
	if id == "" {
		return nil, fmt.Errorf("comp: 项目 id 不能为空: %w", ErrInvalid)
	}
	files, ok, err := c.store.GetFiles(ctx, s, id)
	if err != nil {
		return nil, fmt.Errorf("comp: 读取文件缓存失败: %w", err)
	}
	if !ok {
		switch s {
		case Modrinth:
			files, err = c.filesModrinth(ctx, id)
		case CurseForge:
			files, err = c.filesCurseForge(ctx, id)
		}
		if err != nil {
			return nil, err
		}
		if err := c.store.PutFiles(ctx, s, id, files); err != nil {
			return nil, fmt.Errorf("comp: 写入文件缓存失败: %w", err)
		}
	}
	return FilterFiles(files, filter), nil
}

// File 返回项目指定 id 的文件；不存在时返回 ErrNotFound。
func (c *Client) File(ctx context.Context, s Source, projectID, fileID string) (File, error) {
	if fileID == "" {
		return File{}, fmt.Errorf("comp: 文件 id 不能为空: %w", ErrInvalid)
	}
	files, err := c.Files(ctx, s, projectID, FileFilter{})
	if err != nil {
		return File{}, err
	}
	for _, file := range files {
		if file.ID == fileID {
			return file, nil
		}
	}
	return File{}, fmt.Errorf("comp: 项目 %s 中没有文件 %s: %w", projectID, fileID, ErrNotFound)
}

// LatestCompatibleFile 返回项目最新发布且声明支持 gameVersion 的文件。
// 与 PCL CE 附加项选择一致，按发布时间倒序取第一个匹配版本。
func (c *Client) LatestCompatibleFile(ctx context.Context, s Source, projectID, gameVersion string) (File, error) {
	if gameVersion == "" {
		return File{}, fmt.Errorf("comp: 选择兼容文件需要游戏版本: %w", ErrInvalid)
	}
	files, err := c.Files(ctx, s, projectID, FileFilter{GameVersion: gameVersion})
	if err != nil {
		return File{}, err
	}
	if len(files) == 0 {
		return File{}, fmt.Errorf("comp: 项目 %s 没有支持 Minecraft %s 的文件: %w", projectID, gameVersion, ErrNotFound)
	}
	sort.SliceStable(files, func(i, j int) bool {
		return files[i].PublishedAt.After(files[j].PublishedAt)
	})
	return files[0], nil
}

// Favorites 返回全部收藏。
func (c *Client) Favorites(ctx context.Context) ([]Favorite, error) {
	favs, err := c.store.Favorites(ctx)
	if err != nil {
		return nil, fmt.Errorf("comp: 读取收藏失败: %w", err)
	}
	return favs, nil
}

// ToggleFavorite 开启或关闭一条收藏记录。
func (c *Client) ToggleFavorite(ctx context.Context, s Source, id string, on bool) error {
	if !s.Valid() {
		return fmt.Errorf("comp: 未知资源源 %q: %w", s, ErrInvalid)
	}
	if id == "" {
		return fmt.Errorf("comp: 项目 id 不能为空: %w", ErrInvalid)
	}
	if err := c.store.SetFavorite(ctx, Favorite{Source: s, ProjectID: id, AddedAt: c.now()}, on); err != nil {
		return fmt.Errorf("comp: 更新收藏失败: %w", err)
	}
	return nil
}

// FavoriteGroups 返回用户创建的收藏分组名（不含默认分组）。
func (c *Client) FavoriteGroups(ctx context.Context) ([]string, error) {
	return c.store.FavoriteGroups(ctx)
}

// SetFavoriteGroup 把收藏移动到分组；空字符串表示默认分组。
func (c *Client) SetFavoriteGroup(ctx context.Context, s Source, projectID, group string) error {
	return c.store.SetFavoriteGroup(ctx, s, projectID, group)
}

// CreateFavoriteGroup 创建一个收藏分组。
func (c *Client) CreateFavoriteGroup(ctx context.Context, name string) error {
	return c.store.CreateFavoriteGroup(ctx, name)
}

// RenameFavoriteGroup 重命名收藏分组。
func (c *Client) RenameFavoriteGroup(ctx context.Context, oldName, newName string) error {
	return c.store.RenameFavoriteGroup(ctx, oldName, newName)
}

// DeleteFavoriteGroup 删除收藏分组，组内收藏回到默认分组。
func (c *Client) DeleteFavoriteGroup(ctx context.Context, name string) error {
	return c.store.DeleteFavoriteGroup(ctx, name)
}

// Download 按安装计划将文件下载到 destModsDir，返回已完成文件的落盘路径。
//
// 多文件并发由 queue.Manager 聚合进度与取消；实际传输与校验由注入的
// net.Downloader 完成（失败自动清理 .part）。仅提供 SHA512 的文件在下载后
// 校验 SHA512，不匹配时删除已落盘文件并返回 net.ErrChecksumMismatch。
func (c *Client) Download(ctx context.Context, plan InstallPlan, destModsDir string, onProgress func(net.Progress)) ([]Downloaded, error) {
	if destModsDir == "" {
		return nil, fmt.Errorf("comp: 下载目标目录不能为空: %w", ErrInvalid)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("comp: 下载已取消: %w", err)
	}
	if len(plan.Files) == 0 {
		return nil, nil
	}
	results := make([]Downloaded, len(plan.Files))
	done := make([]bool, len(plan.Files))
	tasks := make([]queue.Task, 0, len(plan.Files))
	for i, file := range plan.Files {
		if err := file.Validate(); err != nil {
			return nil, err
		}
		task := net.Task{URL: file.URL, SHA1: file.SHA1, Size: file.Size}
		if i < len(plan.Tasks) {
			task = plan.Tasks[i]
			if task.URL == "" {
				task.URL = file.URL
			}
			if task.Size == 0 {
				task.Size = file.Size
			}
			if task.SHA1 == "" {
				task.SHA1 = file.SHA1
			}
		}
		if len(task.Sources) == 0 && task.URL != "" {
			task.Sources = sources.For(sources.KindAuto, task.URL, c.cfg.PreferMojang)
		}
		task.Dest = filepath.Join(destModsDir, file.Name)
		task.OnProgress = nil
		dest := task.Dest
		idx := i
		fileCopy := file
		tasks = append(tasks, queue.Task{
			Dest: dest,
			Size: file.Size,
			Execute: func(runCtx context.Context, report func(int64)) error {
				var last int64
				downloadTask := task
				downloadTask.OnProgress = func(p net.Progress) {
					if p.BytesDone > last {
						report(p.BytesDone - last)
						last = p.BytesDone
					}
				}
				if err := c.downloader.Download(runCtx, downloadTask); err != nil {
					return err
				}
				if fileCopy.SHA1 == "" && fileCopy.SHA512 != "" {
					if err := verifySHA512(dest, fileCopy.SHA512); err != nil {
						return err
					}
				}
				results[idx] = Downloaded{File: fileCopy, Path: dest}
				done[idx] = true
				return nil
			},
		})
	}
	concurrency := c.cfg.MaxConcurrentDownloads
	if concurrency < 1 {
		concurrency = c.downloader.Concurrency
	}
	manager := queue.NewManager(concurrency)
	err := manager.Run(ctx, tasks, func(p queue.Progress) {
		if onProgress != nil {
			onProgress(net.Progress(p))
		}
	})
	downloaded := make([]Downloaded, 0, len(plan.Files))
	for i, ok := range done {
		if ok {
			downloaded = append(downloaded, results[i])
		}
	}
	if err != nil {
		return downloaded, fmt.Errorf("comp: 下载失败: %w", err)
	}
	return downloaded, nil
}

// DownloadFile 下载单个资源文件到指定路径，校验通过后原子移入目标位置。
func (c *Client) DownloadFile(ctx context.Context, file File, dest string, onProgress func(net.Progress)) error {
	if strings.TrimSpace(dest) == "" {
		return fmt.Errorf("comp: 下载目标路径不能为空: %w", ErrInvalid)
	}
	if err := file.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("comp: 创建下载目录失败: %w", err)
	}
	tempDir, err := os.MkdirTemp(filepath.Dir(dest), ".kusa-comp-*")
	if err != nil {
		return fmt.Errorf("comp: 创建下载临时目录失败: %w", err)
	}
	defer os.RemoveAll(tempDir)
	downloaded, err := c.Download(ctx, InstallPlan{Files: []File{file}}, tempDir, onProgress)
	if err != nil {
		return err
	}
	if len(downloaded) != 1 {
		return fmt.Errorf("comp: 下载结果数量异常: %d: %w", len(downloaded), ErrInvalid)
	}
	if err := os.Rename(downloaded[0].Path, dest); err != nil {
		return fmt.Errorf("comp: 保存下载文件失败: %w", err)
	}
	return nil
}

// verifySHA512 校验文件 SHA512；不匹配时删除文件并返回 net.ErrChecksumMismatch。
func verifySHA512(path, want string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("comp: 打开下载文件校验: %w", err)
	}
	defer f.Close()
	h := sha512.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("comp: 计算 SHA512 失败: %w", err)
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, want) {
		os.Remove(path)
		return fmt.Errorf("comp: 校验 sha512 失败: %w", net.ErrChecksumMismatch)
	}
	return nil
}
