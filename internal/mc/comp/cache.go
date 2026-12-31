package comp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const defaultCacheTTL = 30 * time.Minute

// Store 由 app 注入：元数据缓存落 cache/comp/，收藏落 state.db。
type Store interface {
	// GetProject 读取项目缓存，未命中或已过期返回 ok=false。
	GetProject(ctx context.Context, s Source, id string) (Project, bool, error)
	// PutProject 写入项目缓存。
	PutProject(ctx context.Context, p Project) error
	// GetFiles 读取项目文件列表缓存，未命中或已过期返回 ok=false。
	GetFiles(ctx context.Context, s Source, id string) ([]File, bool, error)
	// PutFiles 写入项目文件列表缓存。
	PutFiles(ctx context.Context, s Source, id string, files []File) error
	// Favorites 返回全部收藏。
	Favorites(ctx context.Context) ([]Favorite, error)
	// SetFavorite 开启或关闭一条收藏。
	SetFavorite(ctx context.Context, f Favorite, on bool) error
	// FavoriteGroups 返回用户创建的收藏分组名（不含默认分组）。
	FavoriteGroups(ctx context.Context) ([]string, error)
	// SetFavoriteGroup 移动收藏到指定分组；空字符串表示默认分组。
	SetFavoriteGroup(ctx context.Context, s Source, projectID, group string) error
	// CreateFavoriteGroup 创建一个空收藏分组。
	CreateFavoriteGroup(ctx context.Context, name string) error
	// RenameFavoriteGroup 重命名分组并同步其收藏。
	RenameFavoriteGroup(ctx context.Context, oldName, newName string) error
	// DeleteFavoriteGroup 删除分组，组内收藏移回默认分组。
	DeleteFavoriteGroup(ctx context.Context, name string) error
}

// CacheStore 是基于目录的 Store 实现：元数据缓存 30 分钟过期，收藏落 favorites.json。
type CacheStore struct {
	root string
	ttl  time.Duration
	now  func() time.Time
	mu   sync.Mutex
}

// NewCacheStore 构造以 dir 为根目录的缓存与收藏存储。
func NewCacheStore(dir string) *CacheStore {
	return &CacheStore{root: dir, ttl: defaultCacheTTL, now: time.Now}
}

type projectCacheEntry struct {
	StoredAt time.Time `json:"storedAt"`
	Project  Project   `json:"project"`
}

type filesCacheEntry struct {
	StoredAt time.Time `json:"storedAt"`
	Files    []File    `json:"files"`
}

// GetProject 读取项目缓存；过期或损坏时删除文件并按未命中处理。
func (c *CacheStore) GetProject(ctx context.Context, s Source, id string) (Project, bool, error) {
	if err := ctx.Err(); err != nil {
		return Project{}, false, err
	}
	if !s.Valid() {
		return Project{}, false, fmt.Errorf("comp: 未知资源源 %q: %w", s, ErrInvalid)
	}
	path, err := c.entryPath("projects", s, id)
	if err != nil {
		return Project{}, false, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Project{}, false, nil
		}
		return Project{}, false, fmt.Errorf("comp: 读取项目缓存失败: %w", err)
	}
	var entry projectCacheEntry
	if err := json.Unmarshal(data, &entry); err != nil || entry.Project.ID == "" {
		os.Remove(path)
		return Project{}, false, nil //nolint:nilerr // 缓存损坏视为未命中
	}
	if c.expired(entry.StoredAt) {
		os.Remove(path)
		return Project{}, false, nil
	}
	return entry.Project, true, nil
}

// PutProject 写入项目缓存；按项目 ID 与 Slug 各存一份，便于按 slug 命中。
func (c *CacheStore) PutProject(ctx context.Context, p Project) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !p.Source.Valid() {
		return fmt.Errorf("comp: 未知资源源 %q: %w", p.Source, ErrInvalid)
	}
	keys := []string{p.ID}
	if p.Slug != "" && p.Slug != p.ID {
		keys = append(keys, p.Slug)
	}
	data, err := json.Marshal(projectCacheEntry{StoredAt: c.now(), Project: p})
	if err != nil {
		return fmt.Errorf("comp: 编码项目缓存失败: %w", err)
	}
	for _, key := range keys {
		path, err := c.entryPath("projects", p.Source, key)
		if err != nil {
			return err
		}
		if err := writeFileAtomic(filepath.Dir(path), filepath.Base(path), data); err != nil {
			return fmt.Errorf("comp: 写入项目缓存失败: %w", err)
		}
	}
	return nil
}

// GetFiles 读取项目文件列表缓存；过期或损坏时删除文件并按未命中处理。
func (c *CacheStore) GetFiles(ctx context.Context, s Source, id string) ([]File, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if !s.Valid() {
		return nil, false, fmt.Errorf("comp: 未知资源源 %q: %w", s, ErrInvalid)
	}
	path, err := c.entryPath("files", s, id)
	if err != nil {
		return nil, false, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("comp: 读取文件缓存失败: %w", err)
	}
	var entry filesCacheEntry
	if err := json.Unmarshal(data, &entry); err != nil {
		os.Remove(path)
		return nil, false, nil //nolint:nilerr // 缓存损坏视为未命中
	}
	if c.expired(entry.StoredAt) {
		os.Remove(path)
		return nil, false, nil
	}
	return entry.Files, true, nil
}

// PutFiles 写入项目文件列表缓存。
func (c *CacheStore) PutFiles(ctx context.Context, s Source, id string, files []File) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !s.Valid() {
		return fmt.Errorf("comp: 未知资源源 %q: %w", s, ErrInvalid)
	}
	path, err := c.entryPath("files", s, id)
	if err != nil {
		return err
	}
	data, err := json.Marshal(filesCacheEntry{StoredAt: c.now(), Files: files})
	if err != nil {
		return fmt.Errorf("comp: 编码文件缓存失败: %w", err)
	}
	if err := writeFileAtomic(filepath.Dir(path), filepath.Base(path), data); err != nil {
		return fmt.Errorf("comp: 写入文件缓存失败: %w", err)
	}
	return nil
}

// Favorites 读取收藏列表；文件不存在返回空列表。
func (c *CacheStore) Favorites(ctx context.Context) ([]Favorite, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.readFavorites()
}

// SetFavorite 开启或关闭收藏；重复开启不产生重复条目。
func (c *CacheStore) SetFavorite(ctx context.Context, f Favorite, on bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !f.Source.Valid() || f.ProjectID == "" {
		return fmt.Errorf("comp: 收藏条目缺少合法来源或项目 ID: %w", ErrInvalid)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	favs, err := c.readFavorites()
	if err != nil {
		return err
	}
	idx := -1
	for i, existing := range favs {
		if existing.Source == f.Source && existing.ProjectID == f.ProjectID {
			idx = i
			break
		}
	}
	switch {
	case on && idx >= 0:
		// 已收藏：保持原记录与 AddedAt 不变。
	case on:
		if f.AddedAt.IsZero() {
			f.AddedAt = c.now()
		}
		favs = append(favs, f)
	case idx >= 0:
		favs = append(favs[:idx], favs[idx+1:]...)
	default:
		return nil
	}
	data, err := json.Marshal(favs)
	if err != nil {
		return fmt.Errorf("comp: 编码收藏失败: %w", err)
	}
	if err := writeFileAtomic(c.root, "favorites.json", data); err != nil {
		return fmt.Errorf("comp: 写入收藏失败: %w", err)
	}
	return nil
}

// readFavorites 在持锁状态下读取收藏文件。
func (c *CacheStore) readFavorites() ([]Favorite, error) {
	data, err := os.ReadFile(filepath.Join(c.root, "favorites.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("comp: 读取收藏失败: %w", err)
	}
	var favs []Favorite
	if err := json.Unmarshal(data, &favs); err != nil {
		return nil, fmt.Errorf("comp: 解析收藏失败: %w", err)
	}
	return favs, nil
}

const favoriteGroupsFile = "favorite_groups.json"

// FavoriteGroups 读取用户创建的分组名。
func (c *CacheStore) FavoriteGroups(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.readFavoriteGroups()
}

func (c *CacheStore) readFavoriteGroups() ([]string, error) {
	data, err := os.ReadFile(filepath.Join(c.root, favoriteGroupsFile))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("comp: 读取收藏分组失败: %w", err)
	}
	var groups []string
	if err := json.Unmarshal(data, &groups); err != nil {
		return nil, fmt.Errorf("comp: 解析收藏分组失败: %w", err)
	}
	return groups, nil
}

func (c *CacheStore) writeFavoriteGroups(groups []string) error {
	if groups == nil {
		groups = []string{}
	}
	data, err := json.Marshal(groups)
	if err != nil {
		return fmt.Errorf("comp: 编码收藏分组失败: %w", err)
	}
	return writeFileAtomic(c.root, favoriteGroupsFile, data)
}

func (c *CacheStore) writeFavorites(favs []Favorite) error {
	data, err := json.Marshal(favs)
	if err != nil {
		return fmt.Errorf("comp: 编码收藏失败: %w", err)
	}
	return writeFileAtomic(c.root, "favorites.json", data)
}

// SetFavoriteGroup 把收藏移动到指定分组；目标分组不存在时自动创建。
func (c *CacheStore) SetFavoriteGroup(ctx context.Context, s Source, projectID, group string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	group = strings.TrimSpace(group)
	if !s.Valid() || projectID == "" {
		return fmt.Errorf("comp: 收藏条目缺少合法来源或项目 ID: %w", ErrInvalid)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	favs, err := c.readFavorites()
	if err != nil {
		return err
	}
	idx := -1
	for i := range favs {
		if favs[i].Source == s && favs[i].ProjectID == projectID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("comp: 收藏条目不存在: %w", ErrNotFound)
	}
	if group != "" {
		groups, err := c.readFavoriteGroups()
		if err != nil {
			return err
		}
		found := false
		for _, g := range groups {
			if g == group {
				found = true
				break
			}
		}
		if !found {
			groups = append(groups, group)
			if err := c.writeFavoriteGroups(groups); err != nil {
				return err
			}
		}
	}
	favs[idx].Group = group
	return c.writeFavorites(favs)
}

// CreateFavoriteGroup 创建一个命名分组。
func (c *CacheStore) CreateFavoriteGroup(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("comp: 分组名不能为空: %w", ErrInvalid)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	groups, err := c.readFavoriteGroups()
	if err != nil {
		return err
	}
	for _, g := range groups {
		if g == name {
			return fmt.Errorf("comp: 分组 %q 已存在: %w", name, ErrInvalid)
		}
	}
	groups = append(groups, name)
	return c.writeFavoriteGroups(groups)
}

// RenameFavoriteGroup 重命名分组并同步组内收藏。
func (c *CacheStore) RenameFavoriteGroup(ctx context.Context, oldName, newName string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	oldName, newName = strings.TrimSpace(oldName), strings.TrimSpace(newName)
	if oldName == "" || newName == "" {
		return fmt.Errorf("comp: 分组名不能为空: %w", ErrInvalid)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	groups, err := c.readFavoriteGroups()
	if err != nil {
		return err
	}
	found := false
	for i, g := range groups {
		switch g {
		case oldName:
			found = true
			groups[i] = newName
		case newName:
			return fmt.Errorf("comp: 分组 %q 已存在: %w", newName, ErrInvalid)
		}
	}
	if !found {
		return fmt.Errorf("comp: 分组 %q 不存在: %w", oldName, ErrNotFound)
	}
	favs, err := c.readFavorites()
	if err != nil {
		return err
	}
	for i := range favs {
		if favs[i].Group == oldName {
			favs[i].Group = newName
		}
	}
	if err := c.writeFavorites(favs); err != nil {
		return err
	}
	return c.writeFavoriteGroups(groups)
}

// DeleteFavoriteGroup 删除分组，组内收藏移回默认分组。
func (c *CacheStore) DeleteFavoriteGroup(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("comp: 默认分组不能删除: %w", ErrInvalid)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	groups, err := c.readFavoriteGroups()
	if err != nil {
		return err
	}
	kept := groups[:0]
	found := false
	for _, g := range groups {
		if g == name {
			found = true
			continue
		}
		kept = append(kept, g)
	}
	if !found {
		return fmt.Errorf("comp: 分组 %q 不存在: %w", name, ErrNotFound)
	}
	favs, err := c.readFavorites()
	if err != nil {
		return err
	}
	for i := range favs {
		if favs[i].Group == name {
			favs[i].Group = ""
		}
	}
	if err := c.writeFavorites(favs); err != nil {
		return err
	}
	return c.writeFavoriteGroups(kept)
}

// expired 报告缓存条目是否超过 TTL。
func (c *CacheStore) expired(storedAt time.Time) bool {
	ttl := c.ttl
	if ttl <= 0 {
		ttl = defaultCacheTTL
	}
	return c.now().Sub(storedAt) > ttl
}

// entryPath 计算 projects/files 缓存的落盘路径，并拒绝路径穿越。
func (c *CacheStore) entryPath(kind string, s Source, id string) (string, error) {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, "/\\") {
		return "", fmt.Errorf("comp: 非法缓存标识 %q: %w", id, ErrInvalid)
	}
	return filepath.Join(c.root, kind, string(s), id+".json"), nil
}

// writeFileAtomic 原子写入文件：临时文件完成后 rename。
func writeFileAtomic(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, filepath.Join(dir, name))
}
