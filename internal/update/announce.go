package update

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/NoelOrin/kusa/internal/net"
)

// announcementFile 是公告缓存的固定文件名。
const announcementFile = "announcement.txt"

// FetchAnnouncement 拉取公告文本并缓存到 cacheDir/announcement.txt。
//
// source 为空返回 ErrNotConfigured；拉取失败时回退到上次缓存，缓存也不存在才报错。
func FetchAnnouncement(ctx context.Context, d *net.Downloader, cacheDir, source string) (string, error) {
	if strings.TrimSpace(source) == "" {
		return "", ErrNotConfigured
	}
	if d == nil {
		return "", fmt.Errorf("update: 缺少下载器")
	}
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("update: 获取公告已取消: %w", err)
	}

	dest := filepath.Join(cacheDir, announcementFile)
	task := net.Task{URL: source, Sources: []string{source}, Dest: dest}
	if err := d.Download(ctx, task); err != nil {
		if data, readErr := os.ReadFile(dest); readErr == nil {
			return string(data), nil
		}
		return "", fmt.Errorf("update: 获取公告失败: %w", err)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		return "", fmt.Errorf("update: 读取公告缓存失败: %w", err)
	}
	return string(data), nil
}
