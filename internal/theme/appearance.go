package theme

import "fmt"

// Vibrancy 是毛玻璃材质强度。
//
// 取值对应 MyGo 的窗口材质；None 表示不启用系统模糊（此时背景图直接可见）。
type Vibrancy string

const (
	// VibrancyNone 不使用系统毛玻璃。
	VibrancyNone Vibrancy = "none"
	// VibrancyGlass 是较强的玻璃模糊。
	VibrancyGlass Vibrancy = "glass"
	// VibrancyGlassClear 是更通透的玻璃模糊。
	VibrancyGlassClear Vibrancy = "glass-clear"
	// VibrancyMica 是 Windows 11 的云母材质。
	VibrancyMica Vibrancy = "mica"
)

var vibrancies = []Vibrancy{VibrancyNone, VibrancyGlass, VibrancyGlassClear, VibrancyMica}

// Appearance 描述窗口的外观：背景图、不透明度与毛玻璃。
//
// 三者共同决定「看得见多少背景」：Opacity 降低整体不透明度，
// Vibrancy 让系统在窗口背后做真实模糊，Background 提供一张底图。
type Appearance struct {
	// Background 是背景图路径（相对数据目录或绝对路径）；空表示纯色背景。
	Background string `json:"background,omitempty"`
	// Opacity 是内容层不透明度，0 到 1；0 视为 1（完全不透明）。
	Opacity float32 `json:"opacity,omitempty"`
	// Vibrancy 是毛玻璃材质。
	Vibrancy Vibrancy `json:"vibrancy,omitempty"`
	// Blur 是背景图的模糊半径（DIP）；0 表示不模糊。
	Blur int `json:"blur,omitempty"`
}

// Normalize 补齐默认值。
func (a Appearance) Normalize() Appearance {
	out := a
	if out.Opacity == 0 {
		out.Opacity = 1
	}
	if out.Vibrancy == "" {
		out.Vibrancy = VibrancyNone
	}
	return out
}

// Validate 校验外观参数。
func (a Appearance) Validate() error {
	n := a.Normalize()

	if n.Opacity <= 0 || n.Opacity > 1 {
		return fmt.Errorf("theme: opacity %v 必须在 (0, 1] 之间", n.Opacity)
	}
	if n.Blur < 0 {
		return fmt.Errorf("theme: blur %d 不能为负", n.Blur)
	}
	if !contains(vibrancies, n.Vibrancy) {
		return fmt.Errorf("theme: vibrancy %q 未知（可选：%s）", n.Vibrancy, join(vibrancies))
	}
	return nil
}

// Vibrancies 返回全部可选材质。
func Vibrancies() []Vibrancy { return append([]Vibrancy(nil), vibrancies...) }

// BlurSigma 把配置的 Blur 转成高斯标准差。
//
// CSS 的 filter: blur(r) 与高斯 sigma 的关系是 sigma = r / 3；
// 配置里写的是「看起来模糊多少像素」的直觉值，换算后再交给渲染层，
// 这样不同实现之间观感一致。
func (a Appearance) BlurSigma() float32 {
	n := a.Normalize()
	if n.Blur <= 0 {
		return 0
	}
	return float32(n.Blur) / 3
}
