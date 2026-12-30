package auth

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
)

// Skin 是玩家当前皮肤信息。
type Skin struct {
	// PlayerName 是角色名。
	PlayerName string
	// UUID 是带连字符的账号 UUID。
	UUID string
	// TextureURL 是皮肤纹理地址。
	TextureURL string
	// Model 是皮肤模型：slim 或 classic。
	Model string
}

// skinProvider 是 Provider 的皮肤扩展能力，仅包内实现。
type skinProvider interface {
	skin(ctx context.Context, account Account, tok Token) (Skin, error)
}

// Skin 查询指定账号的当前皮肤；离线账号不支持皮肤查询。
func (m *Manager) Skin(ctx context.Context, id string) (Skin, error) {
	idt, err := m.Identity(ctx, id)
	if err != nil {
		return Skin{}, err
	}
	p, ok := m.Providers[idt.Account.Method]
	if !ok || p == nil {
		return Skin{}, fmt.Errorf("auth: 账号认证方式 %q: %w", idt.Account.Method, ErrUnsupportedMethod)
	}
	sp, ok := p.(skinProvider)
	if !ok {
		return Skin{}, fmt.Errorf("auth: 账号认证方式 %q 不支持皮肤查询: %w", idt.Account.Method, ErrUnsupportedMethod)
	}
	return sp.skin(ctx, idt.Account, idt.Token)
}

// SetSkin 校验 PNG 尺寸与模型后上传指定账号的皮肤；不支持上传的认证方式返回 ErrUnsupportedMethod。
func (m *Manager) SetSkin(ctx context.Context, id string, pngData []byte, model string) error {
	idt, err := m.Identity(ctx, id)
	if err != nil {
		return err
	}
	p, ok := m.Providers[idt.Account.Method]
	if !ok || p == nil {
		return fmt.Errorf("auth: 账号认证方式 %q: %w", idt.Account.Method, ErrUnsupportedMethod)
	}
	return SetSkin(ctx, p, idt.Token, pngData, model)
}

// skin 读取 Yggdrasil /session/minecraft/profile/<uuid> 并解码 textures.SKIN。
func (p *YggdrasilProvider) skin(ctx context.Context, account Account, _ Token) (Skin, error) {
	server := account.Server
	if server == "" {
		server = p.Server
	}
	server, err := validateYggdrasilServer(server)
	if err != nil {
		return Skin{}, err
	}
	uuid := strings.ReplaceAll(account.UUID, "-", "")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server+"/session/minecraft/profile/"+url.PathEscape(uuid), nil)
	if err != nil {
		return Skin{}, fmt.Errorf("auth: 创建 Yggdrasil 皮肤请求: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return Skin{}, fmt.Errorf("auth: 请求 Yggdrasil 皮肤资料: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Skin{}, fmt.Errorf("auth: 读取 Yggdrasil 皮肤资料: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Skin{}, fmt.Errorf("auth: 获取 Yggdrasil 皮肤资料失败: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var profile struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Properties []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(data, &profile); err != nil {
		return Skin{}, fmt.Errorf("auth: 解析 Yggdrasil 皮肤资料: %w", err)
	}
	var encoded string
	for _, prop := range profile.Properties {
		if prop.Name == "textures" {
			encoded = prop.Value
			break
		}
	}
	if encoded == "" {
		return Skin{}, fmt.Errorf("auth: Yggdrasil 资料缺少 textures 属性")
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return Skin{}, fmt.Errorf("auth: 解码 Yggdrasil textures: %w", err)
	}
	var textures struct {
		Textures struct {
			SKIN struct {
				URL      string `json:"url"`
				Metadata struct {
					Model string `json:"model"`
				} `json:"metadata"`
			} `json:"SKIN"`
		} `json:"textures"`
	}
	if err := json.Unmarshal(raw, &textures); err != nil {
		return Skin{}, fmt.Errorf("auth: 解析 Yggdrasil textures: %w", err)
	}
	if textures.Textures.SKIN.URL == "" {
		return Skin{}, fmt.Errorf("auth: Yggdrasil 资料缺少皮肤纹理地址")
	}
	name := profile.Name
	if name == "" {
		name = account.Username
	}
	skinUUID := normalizeUUID(profile.ID)
	if profile.ID == "" {
		skinUUID = account.UUID
	}
	model := "classic"
	if textures.Textures.SKIN.Metadata.Model == "slim" {
		model = "slim"
	}
	return Skin{PlayerName: name, UUID: skinUUID, TextureURL: textures.Textures.SKIN.URL, Model: model}, nil
}

// skin 从 Microsoft 角色资料读取当前皮肤。
func (p *MicrosoftProvider) skin(ctx context.Context, _ Account, tok Token) (Skin, error) {
	profile, err := p.fetchProfile(ctx, tok.AccessToken)
	if err != nil {
		return Skin{}, err
	}
	if len(profile.Skins) == 0 || profile.Skins[0].URL == "" {
		return Skin{}, fmt.Errorf("auth: 账号没有皮肤")
	}
	model := "classic"
	if profile.Skins[0].Variant == "slim" {
		model = "slim"
	}
	return Skin{
		PlayerName: profile.Name,
		UUID:       normalizeUUID(profile.ID),
		TextureURL: profile.Skins[0].URL,
		Model:      model,
	}, nil
}

// SetSkin 校验 PNG 尺寸与模型后上传皮肤；不支持上传的认证方式返回 ErrUnsupportedMethod。
func SetSkin(ctx context.Context, p Provider, tok Token, pngData []byte, model string) error {
	if p == nil {
		return fmt.Errorf("auth: 设置皮肤: %w", ErrUnsupportedMethod)
	}
	if model != "slim" && model != "classic" {
		return fmt.Errorf("auth: 皮肤模型 %q 非法（仅支持 slim/classic）", model)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(pngData))
	if err != nil {
		return fmt.Errorf("auth: 皮肤不是有效 PNG: %w", err)
	}
	if cfg.Width != 64 || (cfg.Height != 64 && cfg.Height != 32) {
		return fmt.Errorf("auth: 皮肤尺寸 %dx%d 非法（需 64x64 或 64x32）", cfg.Width, cfg.Height)
	}
	switch v := p.(type) {
	case *MicrosoftProvider:
		return v.uploadSkin(ctx, tok, pngData, model)
	default:
		return fmt.Errorf("auth: 该账号认证方式不支持上传皮肤: %w", ErrUnsupportedMethod)
	}
}

// uploadSkin 用 multipart UTF-8 表单 PUT 上传 PNG 皮肤到 Microsoft SkinURL。
func (p *MicrosoftProvider) uploadSkin(ctx context.Context, tok Token, pngData []byte, model string) error {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if err := w.WriteField("variant", model); err != nil {
		return fmt.Errorf("auth: 编码皮肤表单: %w", err)
	}
	part, err := w.CreateFormFile("file", "skin.png")
	if err != nil {
		return fmt.Errorf("auth: 编码皮肤文件: %w", err)
	}
	if _, err := part.Write(pngData); err != nil {
		return fmt.Errorf("auth: 写入皮肤文件: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("auth: 结束皮肤表单: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, p.Endpoints.SkinURL, &body)
	if err != nil {
		return fmt.Errorf("auth: 创建上传皮肤请求: %w", err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("auth: 上传皮肤: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("auth: 读取上传皮肤响应: %w", err)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("auth: 上传皮肤被拒绝: %w", ErrTokenExpired)
	}
	return fmt.Errorf("auth: 上传皮肤失败: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
}
