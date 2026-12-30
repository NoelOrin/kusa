// Package theme 定义 kusa 的视觉主题并把它转成 MyGo 的 theme.Config。
//
// 主题是数据而不是代码：一份 Theme 描述「用哪个内置主题、要不要换品牌色、
// 还要覆盖哪些 token」，既能硬编码在配置里，也能从 JSON 文件加载。
// 构建 Config 是纯函数，不依赖 GPU，因此可以在测试里逐字段断言。
package theme

import (
	"fmt"
	"strings"
)

// Mode 是明暗模式。
type Mode string

const (
	// ModeLight 固定浅色。
	ModeLight Mode = "light"
	// ModeDark 固定深色。
	ModeDark Mode = "dark"
	// ModeSystem 跟随系统外观。
	ModeSystem Mode = "system"
)

var modes = []Mode{ModeLight, ModeDark, ModeSystem}

// Base 是内置主题标识，决定主题的起点。
type Base string

const (
	// BaseDefault 是 Lobe UI 的原生配色。
	BaseDefault Base = "default"
	// BaseWarm 在原生配色上把容器色向暖色偏移，降低夜间刺眼感。
	BaseWarm Base = "warm"
)

var bases = []Base{BaseDefault, BaseWarm}

// Theme 是一份完整的主题规格。
type Theme struct {
	// Name 是主题名，用于展示与错误信息。
	Name string `json:"name"`
	// Base 是内置主题标识；空视为 default。
	Base Base `json:"base,omitempty"`
	// Mode 是明暗模式；空视为 system。
	Mode Mode `json:"mode,omitempty"`
	// Brand 是可选的品牌色（十六进制）。设置后 Primary 整族会按它派生。
	Brand string `json:"brand,omitempty"`
	// Overrides 是按 token 名覆写的颜色，键名须是 MyGo 认可的 token 名。
	Overrides map[string]string `json:"overrides,omitempty"`
	// Appearance 是窗口外观：背景图、不透明度、毛玻璃。
	Appearance Appearance `json:"appearance,omitempty"`
}

// Normalize 返回补齐默认值后的副本，不做校验。
//
// 嵌套的 Appearance 也要归一化：它的 Opacity 零值代表「未设置」，
// 只归一化顶层会让默认值漏到渲染层。
func (t Theme) Normalize() Theme {
	out := t
	if out.Base == "" {
		out.Base = BaseDefault
	}
	if out.Mode == "" {
		out.Mode = ModeSystem
	}
	out.Appearance = out.Appearance.Normalize()
	return out
}

// Validate 校验主题自洽。这是唯一校验点。
func (t Theme) Validate() error {
	n := t.Normalize()

	if strings.TrimSpace(n.Name) == "" {
		return fmt.Errorf("theme: 主题缺少 name")
	}
	if err := validateName(n.Name); err != nil {
		return err
	}
	if !contains(bases, n.Base) {
		return fmt.Errorf("theme: base %q 未知（可选：%s）", n.Base, join(bases))
	}
	if !contains(modes, n.Mode) {
		return fmt.Errorf("theme: mode %q 未知（可选：%s）", n.Mode, join(modes))
	}
	if n.Brand != "" && !validHex(n.Brand) {
		return fmt.Errorf("theme: brand %q 不是合法十六进制颜色", n.Brand)
	}
	if err := n.Appearance.Validate(); err != nil {
		return err
	}
	for name, value := range n.Overrides {
		if !validHex(value) {
			return fmt.Errorf("theme: overrides[%q] = %q 不是合法十六进制颜色", name, value)
		}
	}
	return nil
}

// validateName 拒绝不能安全用作主题文件名的名字。
//
// 主题名同时是 themes/<name>.json 的文件名，允许中文与空格，
// 但路径分隔符、控制字符与各系统文件名禁用字符会让保存落到目录外或失败。
func validateName(name string) error {
	if name != strings.TrimSpace(name) {
		return fmt.Errorf("theme: 主题名 %q 不能以空白开头或结尾", name)
	}
	if name == "." || name == ".." || strings.ContainsAny(name, `/\<>:"|?*`) {
		return fmt.Errorf("theme: 主题名 %q 含有非法字符", name)
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("theme: 主题名 %q 含有控制字符", name)
		}
	}
	return nil
}

// Default 返回内置默认主题。
func Default() Theme {
	return Theme{Name: "default", Base: BaseDefault, Mode: ModeSystem}
}

// validHex 判断是否为 #RGB 或 #RRGGBB 形式。
func validHex(s string) bool {
	if !strings.HasPrefix(s, "#") {
		return false
	}
	// RGB 版写成 #abc，这里只校验长度与字符集，具体解析交给 MyGo。
	body := s[1:]
	if len(body) != 3 && len(body) != 6 {
		return false
	}
	for _, r := range body {
		switch {
		case r >= '0' && r <= '9':
		case r >= 'a' && r <= 'f':
		case r >= 'A' && r <= 'F':
		default:
			return false
		}
	}
	return true
}

func contains[T comparable](list []T, v T) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func join[T ~string](list []T) string {
	parts := make([]string, 0, len(list))
	for _, item := range list {
		parts = append(parts, string(item))
	}
	return strings.Join(parts, ", ")
}

// Bases 返回全部内置主题标识。
func Bases() []Base { return append([]Base(nil), bases...) }

// Modes 返回全部明暗模式。
func Modes() []Mode { return append([]Mode(nil), modes...) }
