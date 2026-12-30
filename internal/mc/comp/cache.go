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
		return Project{}, false, nil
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
		return nil, false, nil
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
