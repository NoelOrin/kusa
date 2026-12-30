package theme

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"sync"

	"github.com/egoist/mygo/ui"
	mytheme "github.com/lobehub/lobe-mygo/pkg/theme"
)

// Build 把主题规格转成 MyGo 的 Config。
//
// 纯函数：同样的输入永远得到同样的 Config，不依赖 GPU 或系统状态，
// 因此可以在测试里逐字段验证派生结果。
func Build(spec Theme) (*mytheme.Config, error) {
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	n := spec.Normalize()

	light, dark := baseTokens(n.Base)
	if n.Brand != "" {
		brand := ui.Hex(n.Brand)
		derivePrimary(&light, brand, false)
		derivePrimary(&dark, brand, true)
	}

	if err := applyOverrides(&light, n.Overrides); err != nil {
		return nil, err
	}
	if err := applyOverrides(&dark, n.Overrides); err != nil {
		return nil, err
	}
	// 深色不是另一套主题：主题自带配色时，深色 token 从该主题的浅色 token 实时派生。
	if n.Brand != "" || len(n.Overrides) > 0 {
		dark = deriveDark(light, dark)
	}

	return mytheme.NewConfig(light, dark), nil
}

// baseTokens 返回内置主题的明暗两套 token。
func baseTokens(base Base) (light, dark mytheme.Tokens) {
	switch base {
	case BaseWarm:
		light = warmTokens(*mytheme.Light())
		dark = warmTokens(*mytheme.Dark())
	default:
		light = *mytheme.Light()
		dark = *mytheme.Dark()
	}
	return light, dark
}

// warmTokens 把容器色向暖色轻微偏移。
//
// 只动容器与布局底色，不动文字与语义色——后者改了就丢失「红色=错误」的含义。
func warmTokens(t mytheme.Tokens) mytheme.Tokens {
	if t.Dark {
		warm := ui.Hex("#1a1714")
		t.BgContainer = t.BgContainer.MixOklab(warm, 0.35)
		t.BgLayout = t.BgLayout.MixOklab(warm, 0.35)
		return t
	}
	warm := ui.Hex("#fdf8f2")
	t.BgContainer = t.BgContainer.MixOklab(warm, 0.5)
	t.BgLayout = t.BgLayout.MixOklab(warm, 0.5)
	return t
}

// derivePrimary 按品牌色派生 Primary 整族。
//
// 只改 Primary 本身不够：Hover/Active 若保持 Lobe UI 原值，按钮悬停会跳色；
// PrimaryForeground 若不变，深色主色上的文字会看不清。
func derivePrimary(t *mytheme.Tokens, brand ui.Color, dark bool) {
	t.Primary = brand
	// 深色主题往亮处推，浅色往暗处推，保证 hover 有可见反馈。
	if dark {
		t.PrimaryHover = brand.MixOklab(ui.Hex("#ffffff"), 0.15)
		t.PrimaryActive = brand.MixOklab(ui.Hex("#000000"), 0.15)
	} else {
		t.PrimaryHover = brand.MixOklab(ui.Hex("#000000"), 0.12)
		t.PrimaryActive = brand.MixOklab(ui.Hex("#000000"), 0.24)
	}

	// 亮主色配深字，暗主色配浅字。
	if relativeLuminance(brand) > 0.6 {
		t.PrimaryForeground = ui.Hex("#1f1f1f")
	} else {
		t.PrimaryForeground = ui.Hex("#ffffff")
	}

	t.PrimaryBorder = t.PrimaryHover
	t.PrimaryBorderHover = t.PrimaryActive
	t.PrimaryText = brand
	t.PrimaryTextHover = t.PrimaryHover
	t.PrimaryTextActive = t.PrimaryActive
}

// relativeLuminance 按 WCAG 公式计算相对亮度，决定配深字还是浅字。
func relativeLuminance(c ui.Color) float64 {
	channel := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

// applyOverrides 按 token 名覆写颜色。
//
// 只接受 MyGo 认可的 token 名：写错名字静默忽略会让用户以为改了却没生效，
// 所以直接报错。
func applyOverrides(t *mytheme.Tokens, overrides map[string]string) error {
	if len(overrides) == 0 {
		return nil
	}

	// 排序只为让错误信息稳定可复现。
	names := make([]string, 0, len(overrides))
	for name := range overrides {
		names = append(names, name)
	}
	sort.Strings(names)

	// 先全部校验再全部写入：避免一半覆写生效、一半报错的中间态。
	for _, name := range names {
		if !isColorToken(name) {
			return fmt.Errorf("theme: 未知颜色 token %q", name)
		}
	}
	for _, name := range names {
		setColor(t, name, ui.Hex(overrides[name]))
	}
	return nil
}

// isColorToken 判断 name 是否是 Tokens 上的一个颜色字段。
//
// 不用 mytheme.ColorTokenNames()：上游那份名单只列 122 个名字，
// 而结构体有 188 个颜色字段，两者不一致。以结构体为准才不会有
// 「能覆写却说不合法」或反之的矛盾。
func isColorToken(name string) bool {
	field, ok := colorFields()[name]
	return ok && field
}

// colorFields 是从 Tokens 结构体反射出的「字段名 → 是否颜色」表。
var colorFields = sync.OnceValue(func() map[string]bool {
	out := make(map[string]bool)
	t := reflect.TypeOf(mytheme.Tokens{})
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Type == colorType {
			out[f.Name] = true
		}
	}
	return out
})

// setColor 按字段名写入 token 颜色。
//
// 用反射而不是 188 个 case：MyGo 的 Token 列表由代码生成且会随上游增长，
// 手写 switch 必然滞后。Color(name) 已确认名字合法，这里按同名字段写入。
func setColor(t *mytheme.Tokens, name string, value ui.Color) {
	field := reflect.ValueOf(t).Elem().FieldByName(name)
	if !field.IsValid() || !field.CanSet() || field.Type() != colorType {
		return
	}
	field.Set(reflect.ValueOf(value))
}

// colorType 是 ui.Color 的类型，用于反射时确认字段确实是颜色而非尺寸。
var colorType = reflect.TypeOf(ui.Color{})

// KnownTokens 返回全部可覆写的颜色 token 名，按字母序排列。
func KnownTokens() []string {
	fields := colorFields()
	out := make([]string, 0, len(fields))
	for name := range fields {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
