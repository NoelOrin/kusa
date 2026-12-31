package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/nbt"
)

func newGapFixApp(t *testing.T) (*App, context.Context) {
	t.Helper()
	a, _ := newTestApp(t)
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	return a, ctx
}

// 单个损坏存档只跳过自己，不阻断其它存档的列表（旧行为是整批报错 → UI 一直「正在加载」）。
func TestListSavesSkipsCorruptSave(t *testing.T) {
	a, ctx := newGapFixApp(t)
	if err := a.cmdCreateInstance(ctx, "gap-saves", "1.20.4"); err != nil {
		t.Fatalf("cmdCreateInstance: %v", err)
	}
	layout, err := a.instances.Layout("gap-saves")
	if err != nil {
		t.Fatalf("Layout: %v", err)
	}
	good := filepath.Join(layout.SavesDir, "GoodWorld")
	if err := os.MkdirAll(good, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := nbt.WriteGzip(filepath.Join(good, "level.dat"), map[string]any{
		"Data": map[string]any{"LevelName": "好存档", "DataVersion": int32(3700)},
	}); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(layout.SavesDir, "BrokenWorld")
	if err := os.MkdirAll(bad, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "level.dat"), []byte("not gzip"), 0o644); err != nil {
		t.Fatal(err)
	}

	views, err := a.cmdListSaves(ctx, "gap-saves")
	if err != nil {
		t.Fatalf("cmdListSaves 不应因单个损坏存档失败: %v", err)
	}
	if len(views) != 1 || views[0].ID != "GoodWorld" {
		t.Fatalf("views = %+v, want 仅 GoodWorld", views)
	}
}

// 无法解析的 jar 作为错误条目展示，不阻断其余 mod 的列表。
func TestGetInstanceModsReportsBrokenJar(t *testing.T) {
	a, ctx := newGapFixApp(t)
	if err := a.cmdCreateInstance(ctx, "gap-mods", "1.20.4"); err != nil {
		t.Fatalf("cmdCreateInstance: %v", err)
	}
	layout, err := a.instances.Layout("gap-mods")
	if err != nil {
		t.Fatalf("Layout: %v", err)
	}
	if err := os.MkdirAll(layout.ModsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layout.ModsDir, "broken.jar"), []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}

	views, err := a.cmdGetInstanceMods(ctx, "gap-mods")
	if err != nil {
		t.Fatalf("cmdGetInstanceMods: %v", err)
	}
	if len(views) != 1 || views[0].FileName != "broken.jar" || views[0].Err == "" || !views[0].Enabled {
		t.Fatalf("views = %+v, want broken.jar 错误条目（启用）", views)
	}
}

// 登录前的前置校验：Yggdrasil 空用户名/密码与未内置 Microsoft Client ID 都不应发起网络请求。
func TestLoginAccountValidatesBeforeNetwork(t *testing.T) {
	t.Setenv("KUSA_MS_CLIENT_ID", "")
	a, ctx := newGapFixApp(t)
	if _, err := a.cmdLoginAccount(ctx, "yggdrasil", "  ", "", ""); err == nil || !strings.Contains(err.Error(), "用户名") {
		t.Fatalf("空用户名 err = %v", err)
	}
	if _, err := a.cmdLoginAccount(ctx, "yggdrasil", "user", "", ""); err == nil || !strings.Contains(err.Error(), "密码") {
		t.Fatalf("空密码 err = %v", err)
	}
	if _, err := a.cmdLoginAccount(ctx, "microsoft", "", "", ""); err == nil || !strings.Contains(err.Error(), "未内置 Microsoft 登录 Client ID") {
		t.Fatalf("未内置 Client ID err = %v", err)
	}
}

// 设置页保存的正版验证方式落盘并立即反映到 UI 状态；缺省按设备代码流。
func TestSaveSettingsMsAuthFlow(t *testing.T) {
	a, ctx := newGapFixApp(t)
	if got := a.UI.Settings.MsAuthFlow; got != config.MsAuthFlowDeviceCode {
		t.Fatalf("默认 UI 正版验证方式 = %q, want %q", got, config.MsAuthFlowDeviceCode)
	}
	view := settingsViewFromConfig(a.Config)
	view.MsAuthFlow = config.MsAuthFlowAuthCode
	if err := a.cmdSaveSettings(ctx, view); err != nil {
		t.Fatalf("cmdSaveSettings: %v", err)
	}
	cfg, err := config.Load(a.DataDir)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if cfg.Launch.MsAuthFlow != config.MsAuthFlowAuthCode || a.UI.Settings.MsAuthFlow != config.MsAuthFlowAuthCode {
		t.Fatalf("正版验证方式未保存: cfg=%q ui=%q", cfg.Launch.MsAuthFlow, a.UI.Settings.MsAuthFlow)
	}
}

// 实例重名错误只带一层 "instance: " 前缀。
func TestDuplicateInstanceErrorSinglePrefix(t *testing.T) {
	a, ctx := newGapFixApp(t)
	if err := a.cmdCreateInstance(ctx, "gap-dup", "1.20.4"); err != nil {
		t.Fatalf("cmdCreateInstance: %v", err)
	}
	err := a.cmdCreateInstance(ctx, "gap-dup", "1.20.4")
	if err == nil {
		t.Fatal("重名创建应报错")
	}
	if strings.Count(err.Error(), "instance:") != 1 {
		t.Fatalf("错误文案前缀重复: %q", err.Error())
	}
}
