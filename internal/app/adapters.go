package app

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/NoelOrin/kusa/internal/mc/auth"
	"github.com/NoelOrin/kusa/internal/mc/comp"
	"github.com/NoelOrin/kusa/internal/mc/link"
	"github.com/NoelOrin/kusa/internal/mc/modpack"
	"github.com/NoelOrin/kusa/internal/net"
	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/store"
)

// httpFetcher 把 net.Downloader 适配为 version.Fetcher 与 loader.Fetcher。
// 相对路径按游戏根目录读取本地文件；远程地址拉取到 cache/fetch 后读回并删除临时文件。
type httpFetcher struct {
	downloader *net.Downloader
	cacheDir   string
	gameRoot   string
}

func (f *httpFetcher) Fetch(ctx context.Context, raw string) ([]byte, error) {
	if !strings.Contains(raw, "://") {
		path := filepath.Join(f.gameRoot, filepath.FromSlash(raw))
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("app: 读取本地文件 %s 失败: %w", path, err)
		}
		return data, nil
	}
	sum := sha1.Sum([]byte(raw))
	dest := filepath.Join(f.cacheDir, "fetch", hex.EncodeToString(sum[:])+".bin")
	if err := f.downloader.Download(ctx, net.Task{URL: raw, Sources: []string{raw}, Dest: dest}); err != nil {
		return nil, fmt.Errorf("app: 拉取 %s 失败: %w", raw, err)
	}
	data, err := os.ReadFile(dest)
	_ = os.Remove(dest)
	if err != nil {
		return nil, fmt.Errorf("app: 读取拉取结果 %s 失败: %w", raw, err)
	}
	return data, nil
}

// detachStarter 把 platform.DetachProcess 适配为 link.DetachedStarter。
type detachStarter struct {
	os platform.OS
}

func (d *detachStarter) Start(ctx context.Context, path string, args, env []string) error {
	return d.os.DetachProcess(ctx, platform.ProcessSpec{Path: path, Args: args, Env: env})
}

// StartProcess 启动脱离子进程并返回 PID，供 ExternalTunnel 记录与停止。
func (d *detachStarter) StartProcess(ctx context.Context, path string, args, env []string) (int, error) {
	return d.os.StartDetachedProcess(ctx, platform.ProcessSpec{Path: path, Args: args, Env: env})
}

// StopProcess 结束由 StartProcess 启动的隧道进程。
func (d *detachStarter) StopProcess(ctx context.Context, pid int) error {
	return d.os.StopProcess(ctx, pid)
}

// serverStore 把 store.Store 适配为 link.ServerStore。
type serverStore struct {
	store *store.Store
}

func (s *serverStore) ListServers(ctx context.Context) ([]link.Server, error) {
	recs, err := s.store.ListServers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]link.Server, len(recs))
	for i, rec := range recs {
		out[i] = link.Server{ID: rec.ID, Name: rec.Name, Addr: rec.Addr, Port: rec.Port, LastLatencyMS: rec.LastLatencyMS}
	}
	return out, nil
}

func (s *serverStore) SaveServer(ctx context.Context, srv link.Server) error {
	return s.store.SaveServer(ctx, store.ServerRecord{ID: srv.ID, Name: srv.Name, Addr: srv.Addr, Port: srv.Port, LastLatencyMS: srv.LastLatencyMS})
}

func (s *serverStore) DeleteServer(ctx context.Context, id int64) error {
	return s.store.DeleteServer(ctx, id)
}

// accountStore 把 store.Store 的账号元数据适配为 auth.AccountStore。
// 账号 ID 使用规范化 UUID；活跃账号以最近使用时间最大的记录为准。
type accountStore struct {
	store *store.Store
}

func (s *accountStore) ListAccounts(ctx context.Context) ([]auth.Account, error) {
	recs, err := s.store.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]auth.Account, len(recs))
	for i, rec := range recs {
		out[i] = auth.Account{
			ID:        rec.UUID,
			Method:    auth.Method(rec.Type),
			Username:  rec.Name,
			UUID:      rec.UUID,
			Server:    rec.Server,
			LastLogin: time.Unix(0, rec.LastUsed),
		}
	}
	return out, nil
}

func (s *accountStore) UpsertAccount(ctx context.Context, a auth.Account) error {
	key := a.UUID
	if key == "" {
		key = a.ID
	}
	recs, err := s.store.ListAccounts(ctx)
	if err != nil {
		return err
	}
	now := time.Now().UnixNano()
	for _, rec := range recs {
		if rec.UUID == key {
			rec.Name = a.Username
			rec.Type = string(a.Method)
			rec.Server = a.Server
			rec.LastUsed = now
			return s.store.SaveAccount(ctx, rec)
		}
	}
	return s.store.SaveAccount(ctx, store.AccountRecord{
		UUID: key, Name: a.Username, Type: string(a.Method), Server: a.Server, LastUsed: now,
	})
}

func (s *accountStore) DeleteAccount(ctx context.Context, id string) error {
	recs, err := s.store.ListAccounts(ctx)
	if err != nil {
		return err
	}
	for _, rec := range recs {
		if rec.UUID == id {
			return s.store.DeleteAccount(ctx, rec.ID)
		}
	}
	return fmt.Errorf("app: 账号 %q: %w", id, store.ErrNotFound)
}

func (s *accountStore) ActiveID(ctx context.Context) (string, error) {
	recs, err := s.store.ListAccounts(ctx)
	if err != nil {
		return "", err
	}
	var best store.AccountRecord
	for _, rec := range recs {
		if rec.LastUsed > best.LastUsed {
			best = rec
		}
	}
	if best.UUID == "" || best.LastUsed <= 0 {
		return "", nil
	}
	return best.UUID, nil
}

func (s *accountStore) SetActiveID(ctx context.Context, id string) error {
	recs, err := s.store.ListAccounts(ctx)
	if err != nil {
		return err
	}
	for _, rec := range recs {
		if rec.UUID == id {
			rec.LastUsed = time.Now().UnixNano()
			return s.store.SaveAccount(ctx, rec)
		}
	}
	return fmt.Errorf("app: 账号 %q: %w", id, store.ErrNotFound)
}

// compFileResolver 把 comp.Client 适配为 modpack.FileResolver。
type compFileResolver struct {
	client *comp.Client
}

// ResolveFile 按项目与文件 id 查询下载地址与 SHA-1；项目 id 全数字视为 CurseForge，其余视为 Modrinth。
func (r compFileResolver) ResolveFile(ctx context.Context, projectID, fileID string) (string, string, error) {
	file, _, err := findCompFile(ctx, r.client, projectID, fileID)
	if err != nil {
		return "", "", err
	}
	return file.URL, file.SHA1, nil
}

// compSource 按项目 id 形态推断资源站。
func compSource(projectID string) comp.Source {
	if allDigits(projectID) {
		return comp.CurseForge
	}
	return comp.Modrinth
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// findCompFile 在项目文件列表中按 id 查找目标文件。
func findCompFile(ctx context.Context, client *comp.Client, projectID, fileID string) (comp.File, comp.Source, error) {
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(fileID) == "" {
		return comp.File{}, "", fmt.Errorf("app: 资源项目与文件 id 均不能为空")
	}
	src := compSource(projectID)
	files, err := client.Files(ctx, src, projectID, comp.FileFilter{})
	if err != nil {
		return comp.File{}, src, fmt.Errorf("app: 获取资源项目 %s 文件失败: %w", projectID, err)
	}
	for _, f := range files {
		if f.ID == fileID {
			return f, src, nil
		}
	}
	return comp.File{}, src, fmt.Errorf("app: 资源项目 %s 未找到文件 %s: %w", projectID, fileID, store.ErrNotFound)
}

var (
	_ modpack.FileResolver = compFileResolver{}
	_ link.ServerStore     = (*serverStore)(nil)
	_ link.DetachedStarter = (*detachStarter)(nil)
	_ auth.AccountStore    = (*accountStore)(nil)
)
