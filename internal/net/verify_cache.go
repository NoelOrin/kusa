package net

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// verifyCacheDelay 是校验缓存落盘的防抖延迟：一批校验结束后只写一次。
const verifyCacheDelay = 2 * time.Second

// verifyEntry 是文件通过 SHA1 校验时的身份快照。
type verifyEntry struct {
	Size    int64  `json:"size"`
	ModTime int64  `json:"mtime"`
	SHA1    string `json:"sha1"`
}

// verifyCache 记住已通过 SHA1 校验的文件（大小、修改时间、摘要），命中时免去重新读盘算哈希。
//
// 缓存只是加速手段：文件损坏、内容或修改时间变化时按未命中处理；
// 缓存文件缺失或解析失败时视为空缓存，不影响下载与校验正确性。
type verifyCache struct {
	mu      sync.Mutex
	path    string
	loaded  bool
	entries map[string]verifyEntry
	dirty   bool
	timer   *time.Timer
}

// lookup 判断 path 是否与最近一次通过校验的快照一致。
func (v *verifyCache) lookup(path string, size, mtime int64, sha1 string) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.loadLocked()
	e, ok := v.entries[path]
	return ok && e.Size == size && e.ModTime == mtime && equalFold(e.SHA1, sha1)
}

// record 记录一次通过校验的文件快照，并安排防抖落盘。
func (v *verifyCache) record(path string, size, mtime int64, sha1 string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.loadLocked()
	next := verifyEntry{Size: size, ModTime: mtime, SHA1: strings.ToLower(sha1)}
	if v.entries[path] == next {
		return
	}
	v.entries[path] = next
	v.dirty = true
	if v.timer == nil {
		v.timer = time.AfterFunc(verifyCacheDelay, v.flush)
	}
}

// forget 删除指定路径的缓存条目，用于发现文件校验失败时及时清理。
func (v *verifyCache) forget(path string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.loadLocked()
	if _, ok := v.entries[path]; !ok {
		return
	}
	delete(v.entries, path)
	v.dirty = true
}

// flush 把脏数据原子写入缓存文件；未配置路径时仅在内存中生效。
func (v *verifyCache) flush() {
	v.mu.Lock()
	v.timer = nil
	if !v.dirty || v.path == "" {
		v.mu.Unlock()
		return
	}
	v.dirty = false
	path := v.path
	snapshot := make(map[string]verifyEntry, len(v.entries))
	for k, e := range v.entries {
		snapshot[k] = e
	}
	v.mu.Unlock()

	data, err := json.Marshal(snapshot)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}

func (v *verifyCache) loadLocked() {
	if v.loaded {
		return
	}
	v.loaded = true
	v.entries = map[string]verifyEntry{}
	if v.path == "" {
		return
	}
	data, err := os.ReadFile(v.path)
	if err != nil {
		return
	}
	var entries map[string]verifyEntry
	if err := json.Unmarshal(data, &entries); err != nil || entries == nil {
		return
	}
	v.entries = entries
}

// verifyState 返回下载器的校验缓存，首次使用时惰性创建。
func (d *Downloader) verifyState() *verifyCache {
	d.verifyOnce.Do(func() {
		d.verify = &verifyCache{path: d.VerifyCachePath}
	})
	return d.verify
}

// rememberVerified 在下载成功后记录已校验文件的快照，供后续下载直接复用。
func (d *Downloader) rememberVerified(task Task) {
	if task.SHA1 == "" {
		return
	}
	info, err := os.Stat(task.Dest)
	if err != nil || info.IsDir() {
		return
	}
	d.verifyState().record(task.Dest, info.Size(), info.ModTime().UnixNano(), task.SHA1)
}

// FlushVerifyCache 立即把校验缓存写入磁盘，供退出前与测试同步落盘。
func (d *Downloader) FlushVerifyCache() {
	d.verifyState().flush()
}
