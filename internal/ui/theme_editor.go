package ui

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/theme"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// defaultCustomThemeName 是新建自定义主题时的默认名称。
const defaultCustomThemeName = "custom"

// themeTokenFields 是编辑器暴露的常用颜色 token，顺序即页面顺序。
var themeTokenFields = []struct {
	token string
	label i18n.Key
}{
	{"BgBase", i18n.ThemeCustomTokenBgBase},
	{"BgContainer", i18n.ThemeCustomTokenBgContainer},
	{"Text", i18n.ThemeCustomTokenText},
	{"TextSecondary", i18n.ThemeCustomTokenTextSecondary},
	{"Border", i18n.ThemeCustomTokenBorder},
}

// ThemeEditorDraft 是自定义主题编辑器的可编辑草稿，字段对应 theme.Theme 与 Appearance。
// 编辑器未暴露的 token 覆写保存在 extraOverrides 中，保存时原样带回。
type ThemeEditorDraft struct {
	Name       string
	Base       string
	Mode       string
	Brand      string
	Background string
	Opacity    float64
	Vibrancy   string
	Blur       float64

	BgBase        string
	BgContainer   string
	Text          string
	TextSecondary string
	Border        string

	extraOverrides map[string]string
}

// tokenPtr 返回常用 token 对应的可写输入字段；未知 token 返回 nil。
func (d *ThemeEditorDraft) tokenPtr(token string) *string {
	switch token {
	case "BgBase":
		return &d.BgBase
	case "BgContainer":
		return &d.BgContainer
	case "Text":
		return &d.Text
	case "TextSecondary":
		return &d.TextSecondary
	case "Border":
		return &d.Border
	default:
		return nil
	}
}

// Spec 把编辑草稿转成主题规格；留空的颜色输入表示不覆写该 token。
func (d *ThemeEditorDraft) Spec() theme.Theme {
	overrides := make(map[string]string, len(d.extraOverrides)+len(themeTokenFields))
	for name, value := range d.extraOverrides {
		overrides[name] = value
	}
	for _, f := range themeTokenFields {
		value := strings.TrimSpace(*d.tokenPtr(f.token))
		if value == "" {
			delete(overrides, f.token)
			continue
		}
		overrides[f.token] = value
	}
	if len(overrides) == 0 {
		overrides = nil
	}
	return theme.Theme{
		Name:      strings.TrimSpace(d.Name),
		Base:      theme.Base(strings.TrimSpace(d.Base)),
		Mode:      theme.Mode(strings.TrimSpace(d.Mode)),
		Brand:     strings.TrimSpace(d.Brand),
		Overrides: overrides,
		Appearance: theme.Appearance{
			Background: strings.TrimSpace(d.Background),
			Opacity:    float32(d.Opacity),
			Vibrancy:   theme.Vibrancy(strings.TrimSpace(d.Vibrancy)),
			Blur:       int(math.Round(d.Blur)),
		},
	}
}

// themeEditorFromSpec 把主题规格填入编辑草稿，未暴露的 token 原样保留。
func themeEditorFromSpec(spec theme.Theme) ThemeEditorDraft {
	n := spec.Normalize()
	d := ThemeEditorDraft{
		Name:           n.Name,
		Base:           string(n.Base),
		Mode:           string(n.Mode),
		Brand:          n.Brand,
		Background:     n.Appearance.Background,
		Opacity:        float64(n.Appearance.Opacity),
		Vibrancy:       string(n.Appearance.Vibrancy),
		Blur:           float64(n.Appearance.Blur),
		extraOverrides: map[string]string{},
	}
	for name, value := range n.Overrides {
		if ptr := d.tokenPtr(name); ptr != nil {
			*ptr = value
			continue
		}
		d.extraOverrides[name] = value
	}
	return d
}

// uniqueCustomThemeName 返回未占用的自定义主题名，避免新建时覆盖已有自定义主题。
func (s *State) uniqueCustomThemeName() string {
	if _, ok := s.Themes[defaultCustomThemeName]; !ok {
		return defaultCustomThemeName
	}
	for i := 2; ; i++ {
		name := fmt.Sprintf("%s-%d", defaultCustomThemeName, i)
		if _, ok := s.Themes[name]; !ok {
			return name
		}
	}
}

// loadThemeEditor 用主题规格填充编辑器；内置主题作为新自定义主题的起点时换一个未占用的名字。
func (s *State) loadThemeEditor(spec theme.Theme) {
	d := themeEditorFromSpec(spec)
	if theme.IsBuiltinName(d.Name) {
		d.Name = s.uniqueCustomThemeName()
	}
	s.ThemeEditor = d
	s.themeEditorReady = true
}

// reloadThemeEditorFor 按主题名刷新编辑器；找不到时回退当前生效主题。
func (s *State) reloadThemeEditorFor(name string) {
	if spec, ok := s.Themes[name]; ok {
		s.loadThemeEditor(spec)
		return
	}
	if s.Theme != nil && s.Theme.Current() != nil {
		s.loadThemeEditor(s.Theme.Current().Theme)
		return
	}
	s.loadThemeEditor(theme.Launcher())
}

// reloadThemeEditorFromActive 按当前生效主题刷新编辑器。
func (s *State) reloadThemeEditorFromActive() {
	s.reloadThemeEditorFor(s.Settings.ThemeName)
}

// ensureThemeEditor 在首次进入个性化页时按当前生效主题初始化编辑器。
func (s *State) ensureThemeEditor() {
	if s.themeEditorReady {
		return
	}
	s.reloadThemeEditorFromActive()
}

// selectedCustomTheme 返回当前选中且存在的自定义主题名；内置主题与内置色板不可删除。
func (s *State) selectedCustomTheme() (string, bool) {
	name := s.SettingsDraft.ThemeName
	if name == "" || theme.IsBuiltinName(name) {
		return "", false
	}
	if _, ok := s.Themes[name]; !ok {
		return "", false
	}
	return name, true
}

// setSettingsThemeName 把主题名同步到设置快照与草稿，不触碰其他未保存的设置。
func (s *State) setSettingsThemeName(name string) {
	s.Settings.ThemeName = name
	s.settingsSeen.ThemeName = name
	s.SettingsDraft.ThemeName = name
}

// saveCustomTheme 保存并应用编辑器里的自定义主题。
func (s *State) saveCustomTheme() {
	spec := s.ThemeEditor.Spec()
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SaveTheme == nil {
			return errActionUnavailable
		}
		if err := s.Commands.SaveTheme(ctx, spec); err != nil {
			return err
		}
		s.setSettingsThemeName(spec.Name)
		s.ThemeEditor = themeEditorFromSpec(spec)
		s.themeEditorReady = true
		return nil
	})
}

// deleteSelectedCustomTheme 删除当前选中的自定义主题；正在使用时后端会恢复默认主题。
func (s *State) deleteSelectedCustomTheme() {
	name, ok := s.selectedCustomTheme()
	if !ok {
		return
	}
	active := s.Settings.ThemeName == name
	s.invoke(func(ctx context.Context) error {
		if s.Commands.DeleteTheme == nil {
			return errActionUnavailable
		}
		if err := s.Commands.DeleteTheme(ctx, name); err != nil {
			return err
		}
		switch {
		case active:
			s.setSettingsThemeName(theme.Launcher().Name)
		case s.SettingsDraft.ThemeName == name:
			s.SettingsDraft.ThemeName = s.Settings.ThemeName
		}
		s.reloadThemeEditorFromActive()
		return nil
	})
}

// resetTheme 恢复启动器默认主题。
func (s *State) resetTheme() {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.ResetTheme == nil {
			return errActionUnavailable
		}
		if err := s.Commands.ResetTheme(ctx); err != nil {
			return err
		}
		s.setSettingsThemeName(theme.Launcher().Name)
		s.reloadThemeEditorFromActive()
		return nil
	})
}

// chooseThemeBackground 选择背景图并写入主题编辑器草稿。
func (s *State) chooseThemeBackground() {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectImageFile == nil {
			return errActionUnavailable
		}
		path, err := s.Commands.SelectImageFile(ctx)
		if err != nil {
			return err
		}
		s.ThemeEditor.Background = path
		return nil
	})
}

// viewThemeEditor 绘制自定义主题编辑器卡片内容。
func (s *State) viewThemeEditor(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	uiHint(c, s.tr(i18n.ThemeCustomHint))

	s.formField(c, i18n.ThemeCustomName, func() {
		field.Input(c, &s.ThemeEditor.Name, field.InputProps{
			Variant: field.InputFilled, Placeholder: s.tr(i18n.ThemeCustomNamePlaceholder),
		}).FillWidth()
	})

	ui.Row(c).FillWidth().Gap(12).Children(func() {
		s.themeSelectField(c, i18n.ThemeCustomBase, &s.ThemeEditor.Base, []field.SelectOption{
			{Value: string(theme.BaseDefault), Label: s.tr(i18n.ThemeBaseDefault)},
			{Value: string(theme.BaseWarm), Label: s.tr(i18n.ThemeBaseWarm)},
		})
		s.themeSelectField(c, i18n.ThemeCustomMode, &s.ThemeEditor.Mode, []field.SelectOption{
			{Value: string(theme.ModeSystem), Label: s.tr(i18n.ThemeModeSystem)},
			{Value: string(theme.ModeLight), Label: s.tr(i18n.ThemeModeLight)},
			{Value: string(theme.ModeDark), Label: s.tr(i18n.ThemeModeDark)},
		})
	})

	ui.Column(c).FillWidth().Gap(4).Children(func() {
		uiLabel(c, s.tr(i18n.ThemeCustomBrand))
		ui.Row(c).FillWidth().Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
			for _, preset := range theme.Presets() {
				brand := preset.Brand
				b := ui.ButtonBase(c).Size(24, 24).Radius(8).Shrink(0).Cursor(ui.CursorPointer).
					Background(ui.Hex(brand)).Border(1, tk.BorderSecondary).Transition(motion.Fade)
				switch {
				case strings.EqualFold(s.ThemeEditor.Brand, brand):
					b = b.Border(2, tk.Text)
				case b.Hovered():
					b = b.Border(1, tk.TextSecondary)
				}
				if b.Clicked() {
					s.ThemeEditor.Brand = brand
				}
				motion.Pressable(b)
			}
		})
		field.Input(c, &s.ThemeEditor.Brand, field.InputProps{
			Variant: field.InputFilled, Placeholder: s.tr(i18n.ThemeCustomBrandPlaceholder),
		}).FillWidth()
		uiHint(c, s.tr(i18n.ThemeCustomBrandHint))
	})

	uiLabel(c, s.tr(i18n.ThemeCustomTokens))
	for start := 0; start < len(themeTokenFields); start += 3 {
		end := min(start+3, len(themeTokenFields))
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			for _, f := range themeTokenFields[start:end] {
				f := f
				ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
					uiLabel(c, s.tr(f.label)).SingleLine()
					field.Input(c, s.ThemeEditor.tokenPtr(f.token), field.InputProps{
						Variant: field.InputFilled, Placeholder: s.tr(i18n.ThemeCustomColorPlaceholder),
					}).FillWidth()
				})
			}
		})
	}

	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
		ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
			uiLabel(c, s.tr(i18n.ThemeCustomBackground))
			field.Input(c, &s.ThemeEditor.Background, field.InputProps{
				Variant: field.InputFilled, Placeholder: s.tr(i18n.ThemeCustomBackgroundPlaceholder),
			}).FillWidth()
		})
		choose := uiButtonSecondary(c, s.tr(i18n.ActionChooseFile))
		if choose.Clicked() {
			s.chooseThemeBackground()
		}
	})

	ui.Row(c).FillWidth().Gap(12).Children(func() {
		s.themeNumberField(c, i18n.ThemeCustomOpacity, &s.ThemeEditor.Opacity, 0.05, 1, 0.05, 2)
		s.themeNumberField(c, i18n.ThemeCustomBlur, &s.ThemeEditor.Blur, 0, 128, 1, 0)
		s.themeSelectField(c, i18n.ThemeCustomVibrancy, &s.ThemeEditor.Vibrancy, []field.SelectOption{
			{Value: string(theme.VibrancyNone), Label: s.tr(i18n.ThemeVibrancyNone)},
			{Value: string(theme.VibrancyGlass), Label: s.tr(i18n.ThemeVibrancyGlass)},
			{Value: string(theme.VibrancyGlassClear), Label: s.tr(i18n.ThemeVibrancyGlassClear)},
			{Value: string(theme.VibrancyMica), Label: s.tr(i18n.ThemeVibrancyMica)},
		})
	})

	ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		save := uiButton(c, s.tr(i18n.ActionSaveTheme), 32)
		if save.Clicked() {
			s.saveCustomTheme()
		}
		if _, ok := s.selectedCustomTheme(); ok {
			del := uiButtonSecondary(c, s.tr(i18n.ActionDeleteTheme))
			if del.Clicked() {
				s.deleteSelectedCustomTheme()
			}
		}
		reset := uiButtonSecondary(c, s.tr(i18n.ActionResetTheme))
		if reset.Clicked() {
			s.resetTheme()
		}
		uiHint(c, s.tr(i18n.ThemeCustomActionHint))
	})
}

// themeSelectField 绘制等宽的一列下拉选择。
func (s *State) themeSelectField(c *ui.Context, labelKey i18n.Key, value *string, options []field.SelectOption) {
	ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
		uiLabel(c, s.tr(labelKey)).SingleLine()
		field.Select(c, value, field.SelectProps{Variant: field.InputFilled, Options: options}).FillWidth()
	})
}

// themeNumberField 绘制等宽的一列数字输入，精度由调用方指定。
func (s *State) themeNumberField(c *ui.Context, labelKey i18n.Key, value *float64, min, max, step float64, precision int) {
	ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
		uiLabel(c, s.tr(labelKey)).SingleLine()
		field.InputNumber(c, value, field.InputNumberProps{
			Variant: field.InputFilled, Min: min, Max: max, Step: step, Precision: precision,
		}).FillWidth()
	})
}
