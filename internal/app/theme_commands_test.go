package app

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/theme"
)

// writeTestPNG 生成一张最小 PNG，供背景图测试使用。
func writeTestPNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 200, G: 100, B: 50, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSaveCustomThemePersistsAndAppliesImmediately(t *testing.T) {
	a, fake := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	bgPath := filepath.Join(a.DataDir, "bg.png")
	writeTestPNG(t, bgPath)

	spec := theme.Theme{
		Name:      "mine",
		Base:      theme.BaseWarm,
		Mode:      theme.ModeDark,
		Brand:     "#123456",
		Overrides: map[string]string{"BgContainer": "#101010", "Purple": "#222222"},
		Appearance: theme.Appearance{
			Background: "bg.png", Opacity: 0.8, Vibrancy: theme.VibrancyGlass, Blur: 8,
		},
	}
	if err := a.cmdSaveTheme(context.Background(), spec); err != nil {
		t.Fatalf("cmdSaveTheme: %v", err)
	}

	if a.Config.Theme.Name != "mine" || a.Config.Theme.Mode != theme.ModeDark || a.Config.Theme.Brand != "#123456" {
		t.Fatalf("Config.Theme = %+v", a.Config.Theme)
	}
	if _, ok := a.Themes["mine"]; !ok {
		t.Fatal("Themes 应加入新自定义主题")
	}
	cur := a.Theme.Current()
	if cur == nil || cur.Theme.Name != "mine" || cur.Background == nil {
		t.Fatalf("主题未即时生效: %+v", cur)
	}
	if a.Theme.Mode() != theme.ModeDark {
		t.Fatalf("Mode = %q, want dark", a.Theme.Mode())
	}
	if a.UI.Settings.ThemeName != "mine" {
		t.Fatalf("UI.Settings.ThemeName = %q", a.UI.Settings.ThemeName)
	}

	// 主题文件与配置都应落盘。
	fileSpec, err := theme.ReadFile(filepath.Join(a.DataDir, theme.DirName, "mine.json"))
	if err != nil {
		t.Fatalf("读取主题文件: %v", err)
	}
	if fileSpec.Brand != "#123456" || fileSpec.Appearance.Opacity != 0.8 ||
		fileSpec.Overrides["BgContainer"] != "#101010" || fileSpec.Overrides["Purple"] != "#222222" {
		t.Fatalf("主题文件字段丢失: %+v", fileSpec)
	}
	loaded, err := config.Load(a.DataDir)
	if err != nil {
		t.Fatalf("重新读取配置: %v", err)
	}
	if loaded.Theme.Name != "mine" || loaded.Theme.Brand != "#123456" || loaded.Theme.Appearance.Opacity != 0.8 {
		t.Fatalf("配置未保存自定义主题: %+v", loaded.Theme)
	}

	// 重启后从主题文件恢复同一份主题。
	restarted, err := newApp(fake, &bytes.Buffer{}, "0.1.0")
	if err != nil {
		t.Fatalf("newApp: %v", err)
	}
	defer restarted.Close()
	if restartCur := restarted.Theme.Current(); restartCur == nil || restartCur.Theme.Name != "mine" {
		t.Fatalf("重启后主题 = %+v", restartCur)
	}
}

func TestSaveCustomThemeRejectsInvalidAndBuiltinNames(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	base := theme.Launcher()
	before := a.Config.Theme

	cases := []struct {
		name string
		spec theme.Theme
	}{
		{"内置主题名", func() theme.Theme { s := base; s.Name = "shu"; return s }()},
		{"中性主题名", func() theme.Theme { s := base; s.Name = "default"; return s }()},
		{"路径穿越", func() theme.Theme { s := base; s.Name = "../evil"; return s }()},
		{"非法品牌色", func() theme.Theme { s := base; s.Name = "mine"; s.Brand = "red"; return s }()},
		{"缺失背景图", func() theme.Theme {
			s := base
			s.Name = "mine"
			s.Appearance.Background = "missing.png"
			return s
		}()},
		{"非法不透明度", func() theme.Theme {
			s := base
			s.Name = "mine"
			s.Appearance.Opacity = 1.5
			return s
		}()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := a.cmdSaveTheme(context.Background(), tc.spec); err == nil {
				t.Fatal("非法主题应被拒绝")
			}
		})
	}
	if !reflect.DeepEqual(a.Config.Theme, before) {
		t.Fatalf("失败后配置不应变化: %+v", a.Config.Theme)
	}
	if _, ok := a.Themes["mine"]; ok {
		t.Fatal("失败后不应加入 Themes")
	}
	if _, err := os.Stat(filepath.Join(a.DataDir, theme.DirName, "mine.json")); !os.IsNotExist(err) {
		t.Fatalf("失败后不应写出主题文件: %v", err)
	}
}

func TestDeleteCustomThemeRestoresDefaultWhenActive(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	spec := theme.Launcher()
	spec.Name = "mine"
	spec.Brand = "#123456"
	if err := a.cmdSaveTheme(context.Background(), spec); err != nil {
		t.Fatalf("cmdSaveTheme: %v", err)
	}

	if err := a.cmdDeleteTheme(context.Background(), "mine"); err != nil {
		t.Fatalf("cmdDeleteTheme: %v", err)
	}
	if _, ok := a.Themes["mine"]; ok {
		t.Fatal("删除后 Themes 不应保留主题")
	}
	if _, err := os.Stat(filepath.Join(a.DataDir, theme.DirName, "mine.json")); !os.IsNotExist(err) {
		t.Fatalf("主题文件应被删除: %v", err)
	}
	if a.Config.Theme.Name != theme.Launcher().Name || a.Theme.Current().Theme.Name != theme.Launcher().Name {
		t.Fatalf("删除当前主题后应恢复默认: config=%q current=%q", a.Config.Theme.Name, a.Theme.Current().Theme.Name)
	}
	if a.UI.Settings.ThemeName != theme.Launcher().Name {
		t.Fatalf("UI.Settings.ThemeName = %q", a.UI.Settings.ThemeName)
	}
	loaded, err := config.Load(a.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Theme.Name != theme.Launcher().Name {
		t.Fatalf("配置未恢复默认主题: %+v", loaded.Theme)
	}

	if err := a.cmdDeleteTheme(context.Background(), "shu"); err == nil {
		t.Fatal("内置主题不可删除")
	}
	if err := a.cmdDeleteTheme(context.Background(), "missing"); err == nil {
		t.Fatal("未知主题删除应报错")
	}
}

func TestDeleteInactiveCustomThemeKeepsCurrentTheme(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	spec := theme.Launcher()
	spec.Name = "mine"
	if err := a.cmdSaveTheme(context.Background(), spec); err != nil {
		t.Fatal(err)
	}
	// 切回内置主题，再删除不活跃的自定义主题。
	a.Themes["mine"] = spec
	cfg := a.configSnapshot()
	cfg.Theme = a.Themes["ai"]
	if err := a.SetConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdDeleteTheme(context.Background(), "mine"); err != nil {
		t.Fatalf("cmdDeleteTheme: %v", err)
	}
	if a.Config.Theme.Name != "ai" || a.Theme.Current().Theme.Name != "ai" {
		t.Fatalf("删除非当前主题不应切换: %+v", a.Config.Theme)
	}
}

func TestResetThemeRestoresDefault(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	cfg := a.configSnapshot()
	cfg.Theme = a.Themes["ai"]
	if err := a.SetConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdResetTheme(context.Background()); err != nil {
		t.Fatalf("cmdResetTheme: %v", err)
	}
	if a.Config.Theme.Name != theme.Launcher().Name || a.Theme.Current().Theme.Name != theme.Launcher().Name {
		t.Fatalf("未恢复默认主题: %+v / %+v", a.Config.Theme, a.Theme.Current().Theme)
	}
	loaded, err := config.Load(a.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Theme.Name != theme.Launcher().Name {
		t.Fatalf("配置未保存默认主题: %+v", loaded.Theme)
	}
}

func TestSetThemeModePersistsAndKeepsTheme(t *testing.T) {
	a, fake := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	ctx := context.Background()
	before := a.configSnapshot()
	if err := a.cmdSetThemeMode(ctx, string(theme.ModeDark)); err != nil {
		t.Fatalf("cmdSetThemeMode(dark): %v", err)
	}
	got := a.configSnapshot()
	if got.Theme.Mode != theme.ModeDark || got.Theme.Name != before.Theme.Name {
		t.Fatalf("Config.Theme = %+v，期望保留主题名并切到 dark", got.Theme)
	}
	loaded, err := config.Load(a.DataDir)
	if err != nil || loaded.Theme.Mode != theme.ModeDark {
		t.Fatalf("明暗模式未持久化: %+v, %v", loaded.Theme, err)
	}
	if a.Theme.Mode() != theme.ModeDark || a.Themes[got.Theme.Name].Mode != theme.ModeDark {
		t.Fatalf("运行时主题模式未同步: manager=%v map=%+v", a.Theme.Mode(), a.Themes[got.Theme.Name])
	}
	// 之后再保存其他设置，不应把明暗模式覆盖回浅色。
	if err := a.cmdSaveSettings(ctx, settingsViewFromConfig(got)); err != nil {
		t.Fatalf("cmdSaveSettings: %v", err)
	}
	if after := a.configSnapshot(); after.Theme.Mode != theme.ModeDark {
		t.Fatalf("保存设置后模式被改回: %+v", after.Theme)
	}
	if err := a.cmdSetThemeMode(ctx, "purple"); err == nil {
		t.Fatal("非法明暗模式应报错")
	}
	// 重启后应保留暗色模式，并且内置主题带深色 token 而不是浅色覆写。
	if err := a.cmdSetThemeMode(ctx, string(theme.ModeDark)); err != nil {
		t.Fatalf("cmdSetThemeMode(dark 再次): %v", err)
	}
	restarted, err := newApp(fake, &bytes.Buffer{}, "0.1.0")
	if err != nil {
		t.Fatalf("newApp: %v", err)
	}
	defer restarted.Close()
	if restarted.Theme.Mode() != theme.ModeDark {
		t.Fatalf("重启后模式 = %v, want dark", restarted.Theme.Mode())
	}
	if cur := restarted.Theme.Current(); cur == nil || cur.Config.Tokens(true).BgBase.R > 80 {
		t.Fatalf("重启后深色 token 仍为亮色: %+v", cur)
	}
	if err := a.cmdSetThemeMode(ctx, string(theme.ModeLight)); err != nil {
		t.Fatalf("cmdSetThemeMode(light): %v", err)
	}
	if a.Theme.Mode() != theme.ModeLight {
		t.Fatalf("切回浅色失败: %v", a.Theme.Mode())
	}
}
