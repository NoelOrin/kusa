package ui

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/theme"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func TestThemeEditorDraftRoundTrip(t *testing.T) {
	original := theme.Theme{
		Name:  "mine",
		Base:  theme.BaseWarm,
		Mode:  theme.ModeDark,
		Brand: "#123456",
		Overrides: map[string]string{
			"BgBase":        "#111111",
			"BgContainer":   "#222222",
			"Text":          "#fafafa",
			"TextSecondary": "#cccccc",
			"Border":        "#333333",
			"Purple":        "#444444",
		},
		Appearance: theme.Appearance{
			Background: "bg.png", Opacity: 0.75, Vibrancy: theme.VibrancyGlass, Blur: 12,
		},
	}
	draft := themeEditorFromSpec(original)
	if got := draft.Spec(); !reflect.DeepEqual(got, original) {
		t.Fatalf("往返后 = %+v, want %+v", got, original)
	}

	// 清空常用 token 输入会删除该覆写，编辑器未暴露的 token 原样保留。
	draft.Border = ""
	draft.Brand = " #abcdef "
	spec := draft.Spec()
	if _, ok := spec.Overrides["Border"]; ok {
		t.Fatal("清空 Border 后不应保留覆写")
	}
	if spec.Overrides["Purple"] != "#444444" {
		t.Fatalf("额外覆写丢失: %+v", spec.Overrides)
	}
	if spec.Brand != "#abcdef" {
		t.Fatalf("Brand 应去除首尾空白: %q", spec.Brand)
	}

	// 清空背景与不透明度输入时回到外观默认值。
	draft.Background = ""
	draft.Opacity = 0
	draft.Blur = 0
	spec = draft.Spec()
	if spec.Appearance.Background != "" || spec.Appearance.Blur != 0 {
		t.Fatalf("外观字段 = %+v", spec.Appearance)
	}
}

func TestThemeEditorStartsFromPresetWithFreshName(t *testing.T) {
	s := testState(PageSetupUI)
	s.Themes["custom"] = theme.Theme{Name: "custom"}
	s.Themes["custom-2"] = theme.Theme{Name: "custom-2"}
	preset := theme.Presets()[2] // ai
	s.loadThemeEditor(preset)
	if s.ThemeEditor.Name != "custom-3" {
		t.Fatalf("Name = %q, want custom-3", s.ThemeEditor.Name)
	}
	if s.ThemeEditor.Brand != preset.Brand || s.ThemeEditor.Base != string(preset.Base) {
		t.Fatalf("编辑器未以外观为起点: %+v", s.ThemeEditor)
	}
	if theme.IsBuiltinName(s.ThemeEditor.Name) {
		t.Fatalf("新建自定义主题不应占用内置名: %q", s.ThemeEditor.Name)
	}

	mine := theme.Theme{Name: "mine", Brand: "#112233"}
	s.Themes["mine"] = mine
	s.loadThemeEditor(mine)
	if s.ThemeEditor.Name != "mine" || s.ThemeEditor.Brand != "#112233" {
		t.Fatalf("编辑已有自定义主题应保留原名: %+v", s.ThemeEditor)
	}
}

func TestThemeEditorSaveCommandApplies(t *testing.T) {
	s := testState(PageSetupUI)
	s.ensureThemeEditor()
	s.ThemeEditor = ThemeEditorDraft{
		Name: "mine", Base: string(theme.BaseWarm), Mode: string(theme.ModeDark),
		Brand: "#123456", Background: "bg.png", Opacity: 0.8,
		Vibrancy: string(theme.VibrancyGlass), Blur: 8, BgContainer: "#101010",
	}
	var saved theme.Theme
	s.Commands.SaveTheme = func(ctx context.Context, spec theme.Theme) error {
		saved = spec
		return nil
	}
	s.saveCustomTheme()
	if s.LastError != "" {
		t.Fatalf("LastError = %q", s.LastError)
	}
	if saved.Name != "mine" || saved.Base != theme.BaseWarm || saved.Mode != theme.ModeDark ||
		saved.Brand != "#123456" || saved.Appearance.Opacity != float32(0.8) ||
		saved.Appearance.Vibrancy != theme.VibrancyGlass || saved.Appearance.Blur != 8 ||
		saved.Overrides["BgContainer"] != "#101010" {
		t.Fatalf("保存的主题 = %+v", saved)
	}
	if saved.Overrides["BgBase"] != "" {
		t.Fatalf("未填写的 token 不应进入覆写: %+v", saved.Overrides)
	}
	if s.Settings.ThemeName != "mine" || s.SettingsDraft.ThemeName != "mine" {
		t.Fatalf("保存后主题名未同步: settings=%q draft=%q", s.Settings.ThemeName, s.SettingsDraft.ThemeName)
	}
	if float32(s.ThemeEditor.Opacity) != float32(0.8) || s.ThemeEditor.Vibrancy != string(theme.VibrancyGlass) {
		t.Fatalf("保存后编辑器未同步归一化值: %+v", s.ThemeEditor)
	}
}

func TestThemeEditorSaveFailureKeepsDraft(t *testing.T) {
	s := testState(PageSetupUI)
	s.ensureThemeEditor()
	s.ThemeEditor.Name = "mine"
	s.ThemeEditor.Brand = "not-a-color"
	before := s.ThemeEditor
	s.Commands.SaveTheme = func(ctx context.Context, spec theme.Theme) error {
		return errors.New("brand 非法")
	}
	s.saveCustomTheme()
	if s.LastError != "brand 非法" {
		t.Fatalf("LastError = %q", s.LastError)
	}
	if !reflect.DeepEqual(s.ThemeEditor, before) {
		t.Fatalf("失败后草稿被改动: %+v", s.ThemeEditor)
	}
	if s.Settings.ThemeName != "default" || s.SettingsDraft.ThemeName != "default" {
		t.Fatalf("失败后主题选择不应变化: %q/%q", s.Settings.ThemeName, s.SettingsDraft.ThemeName)
	}
}

func TestThemeEditorDeleteCustomTheme(t *testing.T) {
	s := testState(PageSetupUI)
	mine := theme.Theme{Name: "mine", Brand: "#123456"}
	s.Themes["mine"] = mine
	s.Settings.ThemeName = "mine"
	s.settingsSeen = s.Settings
	s.SettingsDraft.ThemeName = "mine"
	s.loadThemeEditor(mine)
	if _, ok := s.selectedCustomTheme(); !ok {
		t.Fatal("应识别选中的自定义主题")
	}

	var deleted string
	s.Commands.DeleteTheme = func(ctx context.Context, name string) error {
		deleted = name
		delete(s.Themes, name)
		return nil
	}
	s.deleteSelectedCustomTheme()
	if deleted != "mine" {
		t.Fatalf("DeleteTheme 参数 = %q", deleted)
	}
	if s.LastError != "" {
		t.Fatalf("LastError = %q", s.LastError)
	}
	if s.Settings.ThemeName != theme.Launcher().Name || s.SettingsDraft.ThemeName != theme.Launcher().Name {
		t.Fatalf("删除当前主题后应选回默认: %q/%q", s.Settings.ThemeName, s.SettingsDraft.ThemeName)
	}
	if s.ThemeEditor.Brand != theme.Launcher().Brand || theme.IsBuiltinName(s.ThemeEditor.Name) {
		t.Fatalf("删除后编辑器未回到默认主题: %+v", s.ThemeEditor)
	}
}

func TestThemeEditorIgnoresBuiltinForDelete(t *testing.T) {
	s := testState(PageSetupUI)
	s.SettingsDraft.ThemeName = "shu"
	if _, ok := s.selectedCustomTheme(); ok {
		t.Fatal("内置色板不应被视为可删除自定义主题")
	}
	s.SettingsDraft.ThemeName = "missing"
	if _, ok := s.selectedCustomTheme(); ok {
		t.Fatal("不存在的主题不应被视为可删除")
	}
}

func TestThemeEditorDeleteInactiveCustomReturnsDraftToActive(t *testing.T) {
	s := testState(PageSetupUI)
	s.Settings.ThemeName = "shu"
	s.settingsSeen = s.Settings
	s.Themes["mine"] = theme.Theme{Name: "mine", Brand: "#123456"}
	// 只点选了自定义主题，尚未切换生效。
	s.SettingsDraft.ThemeName = "mine"
	s.loadThemeEditor(s.Themes["mine"])
	var deleted string
	s.Commands.DeleteTheme = func(ctx context.Context, name string) error {
		deleted = name
		delete(s.Themes, name)
		return nil
	}
	s.deleteSelectedCustomTheme()
	if deleted != "mine" {
		t.Fatalf("DeleteTheme 参数 = %q", deleted)
	}
	if s.Settings.ThemeName != "shu" || s.SettingsDraft.ThemeName != "shu" {
		t.Fatalf("删除未生效主题后应回到当前生效主题: %q/%q", s.Settings.ThemeName, s.SettingsDraft.ThemeName)
	}
	if s.ThemeEditor.Brand != s.Themes["shu"].Brand {
		t.Fatalf("编辑器未回到当前主题: %+v", s.ThemeEditor)
	}
}

func TestThemeEditorResetAndChooseBackground(t *testing.T) {
	s := testState(PageSetupUI)
	s.Themes["mine"] = theme.Theme{Name: "mine", Brand: "#123456"}
	s.Settings.ThemeName = "mine"
	s.SettingsDraft.ThemeName = "mine"
	s.loadThemeEditor(s.Themes["mine"])

	reset := false
	s.Commands.ResetTheme = func(ctx context.Context) error {
		reset = true
		return nil
	}
	s.resetTheme()
	if !reset {
		t.Fatal("ResetTheme 未调用")
	}
	if s.Settings.ThemeName != theme.Launcher().Name || s.ThemeEditor.Brand != theme.Launcher().Brand {
		t.Fatalf("恢复默认失败: settings=%q editor=%+v", s.Settings.ThemeName, s.ThemeEditor)
	}

	s.Commands.SelectImageFile = func(ctx context.Context) (string, error) { return "/tmp/bg.png", nil }
	s.chooseThemeBackground()
	if s.LastError != "" || s.ThemeEditor.Background != "/tmp/bg.png" {
		t.Fatalf("背景图未写入: err=%q bg=%q", s.LastError, s.ThemeEditor.Background)
	}
}

func TestConfigChangedReloadsThemeEditor(t *testing.T) {
	s := testState(PageSetupUI)
	s.Themes["mine"] = theme.Theme{Name: "mine", Brand: "#123456", Mode: theme.ModeDark}
	s.ensureThemeEditor()
	bus := event.NewBus()
	defer s.Subscribe(bus)()

	bus.Publish(event.TopicConfigChanged, event.ConfigChanged{Theme: "mine"})
	s.drainEvents()

	if s.ThemeEditor.Name != "mine" || s.ThemeEditor.Brand != "#123456" || s.ThemeEditor.Mode != string(theme.ModeDark) {
		t.Fatalf("配置变更后编辑器未重载: %+v", s.ThemeEditor)
	}
}

func TestThemeEditorRendersWithCustomTheme(t *testing.T) {
	for _, lang := range []string{i18n.LangChinese, i18n.LangEnglish} {
		s := testState(PageSetupUI)
		s.Tr = i18n.New(lang)
		s.Settings.Language = lang
		s.ThemeEditor = ThemeEditorDraft{
			Name: "mine", Base: string(theme.BaseWarm), Mode: string(theme.ModeDark),
			Brand: "#123456", Background: "bg.png", Opacity: 0.8,
			Vibrancy: string(theme.VibrancyGlass), Blur: 8, BgBase: "#ffffff",
		}
		s.themeEditorReady = true
		s.Themes["mine"] = theme.Theme{Name: "mine"}
		s.Settings.ThemeName = "mine"
		s.SettingsDraft.ThemeName = "mine"
		tt := ui.NewTester(s.View, 1000, 800)
		if img := tt.Image(); img == nil || img.Bounds().Dx() != 1000 || img.Bounds().Dy() != 800 {
			t.Fatalf("自定义主题编辑器 %s 渲染失败", lang)
		}
	}
}
