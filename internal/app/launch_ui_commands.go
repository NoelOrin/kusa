package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// cmdGetAccountSkinImage 读取指定账号的皮肤纹理 PNG 字节（经统一网络客户端）。
func (a *App) cmdGetAccountSkinImage(ctx context.Context, id string) ([]byte, error) {
	if a.auth == nil {
		return nil, fmt.Errorf("app: 尚未启动")
	}
	if _, offline := a.offlineAccount(ctx, id); offline {
		return a.offlineSkinImage(id)
	}
	skin, err := a.auth.Skin(ctx, id)
	if err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(skin.TextureURL)
	if raw == "" {
		return nil, fmt.Errorf("app: 该账号没有皮肤纹理地址")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("app: 皮肤纹理地址无效")
	}
	client := a.netClient
	if client == nil {
		client = http.DefaultClient
	}
	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, fmt.Errorf("app: 构造皮肤请求失败: %w", err)
	}
	req.Header.Set("User-Agent", "kusa-launcher")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("app: 获取皮肤失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("app: 获取皮肤失败: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if err != nil {
		return nil, fmt.Errorf("app: 读取皮肤失败: %w", err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("app: 皮肤内容为空")
	}
	return data, nil
}

// cmdReadTextFile 读取用户选择/拖入的文本文件（供自定义主页等工作区展示）。
func (a *App) cmdReadTextFile(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("app: 读取文件已取消: %w", err)
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("app: 文件路径不能为空")
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("app: 读取文件失败: %w", err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("app: 目标不是文件: %s", path)
	}
	if info.Size() > 512<<10 {
		return "", fmt.Errorf("app: 文件过大（上限 512 KiB）")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("app: 读取文件失败: %w", err)
	}
	return string(data), nil
}
