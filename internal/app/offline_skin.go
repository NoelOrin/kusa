package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/NoelOrin/kusa/internal/mc/auth"
	"github.com/NoelOrin/kusa/internal/ui"
)

// offlineSkinMeta 是离线皮肤的附带元数据。
type offlineSkinMeta struct {
	Model string `json:"model"`
}

// offlineSkinFiles 返回离线皮肤 PNG 与元数据的路径。
func (a *App) offlineSkinFiles(id string) (pngPath, metaPath string, err error) {
	if strings.TrimSpace(a.DataDir) == "" {
		return "", "", fmt.Errorf("app: 数据目录未初始化")
	}
	if id == "" || strings.ContainsAny(id, `/\`) || id == "." || id == ".." {
		return "", "", fmt.Errorf("app: 账号 ID 非法: %q", id)
	}
	dir := filepath.Join(a.DataDir, "skins")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", fmt.Errorf("app: 创建皮肤目录失败: %w", err)
	}
	return filepath.Join(dir, id+".png"), filepath.Join(dir, id+".json"), nil
}

// offlineSkinView 返回离线账号的本地皮肤视图；未设置时 TextureURL 为空。
func (a *App) offlineSkinView(acc auth.Account) (ui.AccountSkinView, error) {
	pngPath, metaPath, err := a.offlineSkinFiles(acc.ID)
	if err != nil {
		return ui.AccountSkinView{}, err
	}
	view := ui.AccountSkinView{PlayerName: acc.Username, UUID: acc.UUID, Model: "classic", CapeURL: acc.CapeURL}
	if raw, err := os.ReadFile(metaPath); err == nil {
		var meta offlineSkinMeta
		if json.Unmarshal(raw, &meta) == nil && meta.Model != "" {
			view.Model = meta.Model
		}
	}
	if _, err := os.Stat(pngPath); err == nil {
		view.TextureURL = pngPath
	}
	return view, nil
}

// saveOfflineSkin 校验并保存离线账号的本地皮肤。
func (a *App) saveOfflineSkin(id string, data []byte, model string) error {
	if len(data) == 0 {
		return fmt.Errorf("app: 皮肤文件为空")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("app: 皮肤不是有效的 PNG: %w", err)
	}
	switch {
	case cfg.Width == cfg.Height && cfg.Width%64 == 0 && cfg.Width >= 64:
	case cfg.Width == cfg.Height*2 && cfg.Width%64 == 0 && cfg.Width >= 64:
	default:
		return fmt.Errorf("app: 皮肤尺寸不受支持: %dx%d", cfg.Width, cfg.Height)
	}
	switch model {
	case "", "classic":
		model = "classic"
	case "slim":
	default:
		return fmt.Errorf("app: 皮肤模型非法: %q", model)
	}
	pngPath, metaPath, err := a.offlineSkinFiles(id)
	if err != nil {
		return err
	}
	if err := os.WriteFile(pngPath, data, 0o644); err != nil {
		return fmt.Errorf("app: 写入皮肤失败: %w", err)
	}
	meta, err := json.Marshal(offlineSkinMeta{Model: model})
	if err != nil {
		return err
	}
	if err := os.WriteFile(metaPath, meta, 0o644); err != nil {
		return fmt.Errorf("app: 写入皮肤元数据失败: %w", err)
	}
	return nil
}

// offlineSkinImage 读取离线账号的本地皮肤 PNG 字节。
func (a *App) offlineSkinImage(id string) ([]byte, error) {
	pngPath, _, err := a.offlineSkinFiles(id)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(pngPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("app: 离线账号尚未设置本地皮肤")
		}
		return nil, fmt.Errorf("app: 读取离线皮肤失败: %w", err)
	}
	return data, nil
}

// offlineAccount 判断指定账号是否为离线账号。
func (a *App) offlineAccount(ctx context.Context, id string) (auth.Account, bool) {
	idt, err := a.auth.Identity(ctx, id)
	if err != nil {
		return auth.Account{}, false
	}
	return idt.Account, idt.Account.Method == auth.MethodOffline
}
