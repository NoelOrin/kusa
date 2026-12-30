package loader

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// loaderCacheTTL 是版本列表缓存的存活时间。
const loaderCacheTTL = 30 * time.Minute

// cacheFile 是版本列表缓存文件的结构。
type cacheFile struct {
	FetchedAt time.Time `json:"fetchedAt"`
	Entries   []Entry   `json:"entries"`
}

// readCache 读取未过期且可解析的缓存；损坏或过期按未命中处理。
func readCache(dir string, kind Kind, gameVersion string, now time.Time) ([]Entry, bool) {
	data, err := os.ReadFile(cachePath(dir, kind, gameVersion))
	if err != nil {
		return nil, false
	}
	var cached cacheFile
	if err := json.Unmarshal(data, &cached); err != nil {
		return nil, false
	}
	age := now.Sub(cached.FetchedAt)
	if cached.FetchedAt.IsZero() || age < 0 || age > loaderCacheTTL {
		return nil, false
	}
	return cached.Entries, true
}

// writeCache 原子写入版本列表缓存。
func writeCache(dir string, kind Kind, gameVersion string, entries []Entry) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("loader: 创建缓存目录失败: %w", err)
	}
	data, err := json.Marshal(cacheFile{FetchedAt: time.Now(), Entries: entries})
	if err != nil {
		return fmt.Errorf("loader: 序列化缓存失败: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".loader-cache-*.tmp")
	if err != nil {
		return fmt.Errorf("loader: 创建缓存临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("loader: 写入缓存失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("loader: 关闭缓存文件失败: %w", err)
	}
	if err := os.Rename(tmpName, cachePath(dir, kind, gameVersion)); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("loader: 替换缓存文件失败: %w", err)
	}
	return nil
}

// installerDest 返回安装器缓存路径。
func installerDest(cacheDir, fileName string) string {
	return filepath.Join(cacheDir, "installers", fileName)
}
