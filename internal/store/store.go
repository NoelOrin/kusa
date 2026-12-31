// Package store 保存 kusa 的实例分类、收藏、服务器与账号元数据，以及加密凭据。
//
// 默认后端是标准库实现的单文件原子存储，可由 Backend 接口替换为 SQLite；
// 凭据不经 state.db，只经 PutSecret/GetSecret 写入 secrets/。
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// 域内 sentinel error。
var (
	// ErrNotFound 表示请求的记录或分类不存在。
	ErrNotFound = errors.New("store: 记录不存在")
	// ErrClosed 表示 Store 已关闭。
	ErrClosed = errors.New("store: 已关闭")
)

// Backend 是 state.db 的持久化后端，便于替换为 SQLite 等实现。
type Backend interface {
	// Read 返回原始状态字节；空切片表示尚无状态。
	Read(ctx context.Context) ([]byte, error)
	// Write 原子覆写状态字节。
	Write(ctx context.Context, data []byte) error
	// Backup 在状态损坏时保留原始数据，不覆盖当前状态。
	Backup(ctx context.Context, data []byte) error
	// Close 释放后端资源。
	Close() error
}

// Category 是实例分类。
type Category struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// Favorite 是一条收藏记录，Kind 如 "mod"、"world"、"modpack"。
type Favorite struct {
	Kind      string `json:"kind"`
	ProjectID string `json:"projectID"`
	AddedAt   int64  `json:"addedAt"` // Unix 秒
}

// ServerRecord 是一条服务器列表记录。
type ServerRecord struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Addr          string `json:"addr"`
	Port          uint16 `json:"port"`
	LastLatencyMS int64  `json:"lastLatencyMS"`
}

// AccountRecord 是账号元数据；令牌等凭据只存 secrets/，不在此表。
type AccountRecord struct {
	ID       int64  `json:"id"`
	UUID     string `json:"uuid"`
	Name     string `json:"name"`
	Type     string `json:"type"`             // offline / microsoft / yggdrasil
	Server   string `json:"server,omitempty"` // yggdrasil 认证服务器地址
	LastUsed int64  `json:"lastUsed"`         // Unix 秒
}

// dbState 是落盘文档的唯一结构，包含 schema 版本与全部记录。
type dbState struct {
	SchemaVersion int             `json:"schemaVersion"`
	NextID        int64           `json:"nextID"`
	Categories    []Category      `json:"categories"`
	Favorites     []Favorite      `json:"favorites"`
	Servers       []ServerRecord  `json:"servers"`
	Accounts      []AccountRecord `json:"accounts"`
}

func (s *dbState) nextID() int64 {
	s.NextID++
	return s.NextID
}

// Store 是并发安全的元数据存储。
type Store struct {
	mu      sync.Mutex
	backend Backend
	state   dbState
	closed  bool
	// legacyCategories 与 legacyFavorites 保存 schema v1 遗留的实例归属，供 app 启动时迁入 instance.json。
	legacyCategories map[string]int64
	legacyFavorites  []Favorite
}

// TakeLegacyInstanceMeta 取出并清空 schema v1 遗留的实例分类归属与实例收藏。
func (s *Store) TakeLegacyInstanceMeta() (map[string]string, []Favorite) {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make(map[int64]string, len(s.state.Categories))
	for _, c := range s.state.Categories {
		names[c.ID] = c.Name
	}
	cats := make(map[string]string, len(s.legacyCategories))
	for inst, id := range s.legacyCategories {
		if name, ok := names[id]; ok {
			cats[inst] = name
		}
	}
	favs := append([]Favorite(nil), s.legacyFavorites...)
	s.legacyCategories = nil
	s.legacyFavorites = nil
	return cats, favs
}

// Open 打开 path 下的文件存储并确保 schema 已迁移。
func Open(path string) (*Store, error) {
	return OpenWithBackend(fileBackend{path: path})
}

// OpenWithBackend 使用可替换后端创建 Store 并确保 schema 已迁移。
func OpenWithBackend(b Backend) (*Store, error) {
	s := &Store{backend: b}
	if err := s.Migrate(context.Background()); err != nil {
		return nil, err
	}
	return s, nil
}

// Close 释放后端资源；重复调用安全。
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	if err := s.backend.Close(); err != nil {
		return fmt.Errorf("store: 关闭后端失败: %w", err)
	}
	return nil
}

func (s *Store) checkOpen(ctx context.Context) error {
	if s.closed {
		return ErrClosed
	}
	return ctx.Err()
}

// saveLocked 把状态写入后端，成功后才替换内存状态，避免内存与磁盘分叉。
func (s *Store) saveLocked(ctx context.Context, st dbState) error {
	data, err := json.Marshal(st)
	if err != nil {
		return fmt.Errorf("store: 序列化状态失败: %w", err)
	}
	if err := s.backend.Write(ctx, data); err != nil {
		return fmt.Errorf("store: 写入状态失败: %w", err)
	}
	s.state = st
	return nil
}

// Categories 返回全部分类的副本。
func (s *Store) Categories(ctx context.Context) ([]Category, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkOpen(ctx); err != nil {
		return nil, err
	}
	out := make([]Category, len(s.state.Categories))
	copy(out, s.state.Categories)
	return out, nil
}

// AddCategory 新增分类；名称不可重复。
func (s *Store) AddCategory(ctx context.Context, name, color string) (Category, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkOpen(ctx); err != nil {
		return Category{}, err
	}
	if name == "" {
		return Category{}, fmt.Errorf("store: 分类名不能为空")
	}
	st := s.state
	for _, c := range st.Categories {
		if c.Name == name {
			return Category{}, fmt.Errorf("store: 分类 %q 已存在", name)
		}
	}
	cat := Category{ID: st.nextID(), Name: name, Color: color}
	st.Categories = append(append([]Category(nil), st.Categories...), cat)
	if err := s.saveLocked(ctx, st); err != nil {
		return Category{}, err
	}
	return cat, nil
}

// Favorites 返回收藏记录；kind 为空时返回全部，否则按类型过滤。
func (s *Store) Favorites(ctx context.Context, kind string) ([]Favorite, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkOpen(ctx); err != nil {
		return nil, err
	}
	out := make([]Favorite, 0, len(s.state.Favorites))
	for _, f := range s.state.Favorites {
		if kind == "" || f.Kind == kind {
			out = append(out, f)
		}
	}
	return out, nil
}

// ToggleFavorite 切换收藏状态，返回切换后是否已收藏。
func (s *Store) ToggleFavorite(ctx context.Context, kind, projectID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkOpen(ctx); err != nil {
		return false, err
	}
	if kind == "" || projectID == "" {
		return false, fmt.Errorf("store: 收藏的 kind 与 projectID 均不能为空")
	}
	st := s.state
	favs := append([]Favorite(nil), st.Favorites...)
	for i, f := range favs {
		if f.Kind == kind && f.ProjectID == projectID {
			favs = append(favs[:i], favs[i+1:]...)
			st.Favorites = favs
			return false, s.saveLocked(ctx, st)
		}
	}
	favs = append(favs, Favorite{Kind: kind, ProjectID: projectID, AddedAt: time.Now().Unix()})
	st.Favorites = favs
	return true, s.saveLocked(ctx, st)
}

// RenameCategory 重命名分类注册表；实例的分类归属由 instance.json 独立保存。
func (s *Store) RenameCategory(ctx context.Context, oldName, newName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkOpen(ctx); err != nil {
		return err
	}
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return fmt.Errorf("store: 分类名不能为空")
	}
	st := s.state
	idx := -1
	for i, c := range st.Categories {
		if c.Name == oldName {
			idx = i
		}
		if c.Name == newName && oldName != newName {
			return fmt.Errorf("store: 分类 %q 已存在", newName)
		}
	}
	if idx < 0 {
		return fmt.Errorf("store: 分类 %q: %w", oldName, ErrNotFound)
	}
	cats := append([]Category(nil), st.Categories...)
	cats[idx].Name = newName
	next := st
	next.Categories = cats
	return s.saveLocked(ctx, next)
}

// DeleteCategory 从分类注册表删除分类；实例侧的归属清理由调用方负责。
func (s *Store) DeleteCategory(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkOpen(ctx); err != nil {
		return err
	}
	st := s.state
	catID := int64(0)
	found := false
	for _, c := range st.Categories {
		if c.Name == name {
			catID, found = c.ID, true
			break
		}
	}
	if !found {
		return fmt.Errorf("store: 分类 %q: %w", name, ErrNotFound)
	}
	cats := make([]Category, 0, len(st.Categories)-1)
	for _, c := range st.Categories {
		if c.ID != catID {
			cats = append(cats, c)
		}
	}
	next := st
	next.Categories = cats
	return s.saveLocked(ctx, next)
}

// ListServers 返回全部服务器记录的副本。
func (s *Store) ListServers(ctx context.Context) ([]ServerRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkOpen(ctx); err != nil {
		return nil, err
	}
	out := make([]ServerRecord, len(s.state.Servers))
	copy(out, s.state.Servers)
	return out, nil
}

// SaveServer 新增或按 ID 更新服务器记录。
func (s *Store) SaveServer(ctx context.Context, rec ServerRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkOpen(ctx); err != nil {
		return err
	}
	if rec.Addr == "" {
		return fmt.Errorf("store: 服务器地址不能为空")
	}
	st := s.state
	servers := append([]ServerRecord(nil), st.Servers...)
	if rec.ID == 0 {
		rec.ID = st.nextID()
		servers = append(servers, rec)
	} else {
		found := false
		for i := range servers {
			if servers[i].ID == rec.ID {
				servers[i] = rec
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("store: 服务器 %d: %w", rec.ID, ErrNotFound)
		}
	}
	st.Servers = servers
	return s.saveLocked(ctx, st)
}

// DeleteServer 按 ID 删除服务器记录。
func (s *Store) DeleteServer(ctx context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkOpen(ctx); err != nil {
		return err
	}
	st := s.state
	servers := append([]ServerRecord(nil), st.Servers...)
	for i, rec := range servers {
		if rec.ID == id {
			servers = append(servers[:i], servers[i+1:]...)
			st.Servers = servers
			return s.saveLocked(ctx, st)
		}
	}
	return fmt.Errorf("store: 服务器 %d: %w", id, ErrNotFound)
}

// ListAccounts 返回全部账号元数据的副本。
func (s *Store) ListAccounts(ctx context.Context) ([]AccountRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkOpen(ctx); err != nil {
		return nil, err
	}
	out := make([]AccountRecord, len(s.state.Accounts))
	copy(out, s.state.Accounts)
	return out, nil
}

// SaveAccount 新增或按 ID 更新账号元数据。
func (s *Store) SaveAccount(ctx context.Context, rec AccountRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkOpen(ctx); err != nil {
		return err
	}
	if rec.UUID == "" || rec.Name == "" || rec.Type == "" {
		return fmt.Errorf("store: 账号的 uuid、name、type 均不能为空")
	}
	st := s.state
	accounts := append([]AccountRecord(nil), st.Accounts...)
	if rec.ID == 0 {
		rec.ID = st.nextID()
		accounts = append(accounts, rec)
	} else {
		found := false
		for i := range accounts {
			if accounts[i].ID == rec.ID {
				accounts[i] = rec
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("store: 账号 %d: %w", rec.ID, ErrNotFound)
		}
	}
	st.Accounts = accounts
	return s.saveLocked(ctx, st)
}

// DeleteAccount 按 ID 删除账号元数据。
func (s *Store) DeleteAccount(ctx context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkOpen(ctx); err != nil {
		return err
	}
	st := s.state
	accounts := append([]AccountRecord(nil), st.Accounts...)
	for i, rec := range accounts {
		if rec.ID == id {
			accounts = append(accounts[:i], accounts[i+1:]...)
			st.Accounts = accounts
			return s.saveLocked(ctx, st)
		}
	}
	return fmt.Errorf("store: 账号 %d: %w", id, ErrNotFound)
}

// fileBackend 用单文件原子写实现 Backend。
type fileBackend struct{ path string }

func (f fileBackend) Read(context.Context) ([]byte, error) {
	data, err := os.ReadFile(f.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: 读取 %s 失败: %w", f.path, err)
	}
	return data, nil
}

func (f fileBackend) Write(_ context.Context, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return fmt.Errorf("store: 创建状态目录失败: %w", err)
	}
	return writeFileAtomic(filepath.Dir(f.path), filepath.Base(f.path), data, 0o600)
}

func (f fileBackend) Backup(_ context.Context, data []byte) error {
	return writeFileAtomic(filepath.Dir(f.path), filepath.Base(f.path)+".bak", data, 0o600)
}

func (fileBackend) Close() error { return nil }

// writeFileAtomic 在 dir 下写临时文件后 rename，保证落盘原子性。
func writeFileAtomic(dir, name string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(dir, "."+name+"-*.tmp")
	if err != nil {
		return fmt.Errorf("store: 创建临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("store: 写入临时文件失败: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return fmt.Errorf("store: 设置文件权限失败: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("store: 同步临时文件失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("store: 关闭临时文件失败: %w", err)
	}
	if err := os.Rename(tmpName, filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("store: 替换 %s 失败: %w", name, err)
	}
	return nil
}
