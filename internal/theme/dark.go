package theme

import (
	"github.com/egoist/mygo/ui"
	mytheme "github.com/lobehub/lobe-mygo/pkg/theme"
)

// deriveDark 从主题当前的浅色 token 派生深色 token。
//
// 深色不是预设或另一套主题：底色取主题主色按极低比例混入暖墨，文字由主题文字色提亮，
// 主色族在深底上提亮并派生填充；成功、警告等语义色沿用 MyGo 的深色默认。
func deriveDark(light, baseTokens mytheme.Tokens) mytheme.Tokens {
	dark := baseTokens
	white := ui.Hex("#ffffff")
	black := ui.Hex("#000000")
	accent := light.Primary

	// 表面色：暖墨与主题主色混合，让每套主题的深色底带自己的色相。
	base := ui.Hex("#14110e").MixOklab(accent, 0.11)
	dark.BgBase = base
	dark.BgLayout = base
	dark.BgContainer = base.MixOklab(white, 0.055)
	dark.BgContainerSecondary = dark.BgContainer
	dark.BgElevated = base.MixOklab(white, 0.10)
	dark.BgSolid = base.MixOklab(white, 0.16)
	dark.BgSolidHover = base.MixOklab(white, 0.21)
	dark.BgSolidActive = base.MixOklab(white, 0.26)
	dark.Border = base.MixOklab(white, 0.22)
	dark.BorderSecondary = base.MixOklab(white, 0.14)
	dark.BorderDisabled = base.MixOklab(white, 0.09)
	dark.Fill = base.MixOklab(white, 0.13)
	dark.FillSecondary = base.MixOklab(white, 0.18)
	dark.FillTertiary = base.MixOklab(white, 0.085)
	dark.FillQuaternary = base.MixOklab(white, 0.05)
	dark.Split = dark.BorderSecondary

	// 文字色：把主题的文字色按目标亮度提亮，保留各自冷暖倾向。
	text := liftLuminance(light.Text, 0.78)
	dark.Text = text
	dark.TextHeading = text
	dark.TextBase = text
	dark.TextLabel = text
	dark.TextSecondary = liftLuminance(light.TextSecondary, 0.52)
	dark.TextDescription = dark.TextSecondary
	dark.TextTertiary = liftLuminance(light.TextTertiary, 0.34)
	dark.TextQuaternary = liftLuminance(light.TextQuaternary, 0.24)
	dark.TextPlaceholder = dark.TextQuaternary
	dark.TextDisabled = liftLuminance(light.TextDisabled, 0.17)

	// 主色族：在深底上提亮到可读亮度，再派生悬停、填充与前景对比色。
	primary := liftLuminance(accent, 0.16)
	hover := primary.MixOklab(white, 0.14)
	active := primary.MixOklab(black, 0.14)
	primaryText := primary.MixOklab(white, 0.28)
	primaryTextHover := primaryText.MixOklab(white, 0.15)
	primaryTextActive := primaryText.MixOklab(black, 0.10)
	dark.Primary = primary
	dark.PrimaryHover = hover
	dark.PrimaryActive = active
	dark.PrimaryBg = primary.MixOklab(base, 0.82)
	dark.PrimaryBgHover = primary.MixOklab(base, 0.74)
	dark.PrimaryBorder = primary.MixOklab(base, 0.45)
	dark.PrimaryBorderHover = primary
	dark.PrimaryFill = primary.MixOklab(base, 0.35)
	dark.PrimaryFillSecondary = primary.MixOklab(base, 0.55)
	dark.PrimaryFillTertiary = primary.MixOklab(base, 0.78)
	dark.PrimaryFillQuaternary = primary.MixOklab(base, 0.86)
	dark.PrimaryText = primaryText
	dark.PrimaryTextHover = primaryTextHover
	dark.PrimaryTextActive = primaryTextActive
	dark.PrimaryForeground = bestContrast(primary, white, ui.Hex("#1f1b17"))
	dark.Icon = liftLuminance(light.Icon, 0.42)
	dark.IconHover = text
	dark.Link = primaryText
	dark.LinkHover = primaryTextHover
	dark.LinkActive = primaryTextActive
	dark.Error = liftLuminance(light.Error, 0.38)
	dark.ErrorHover = liftLuminance(light.Error, 0.44)
	dark.ErrorActive = liftLuminance(light.Error, 0.32)
	return dark
}

// liftLuminance 把颜色向白色方向混入，直到达到目标相对亮度（保留色相倾向）。
func liftLuminance(c ui.Color, target float64) ui.Color {
	white := ui.Hex("#ffffff")
	for i := 0; i < 60 && relativeLuminance(c) < target; i++ {
		c = c.MixOklab(white, 0.08)
	}
	return c
}

// bestContrast 在深/浅两个候选前景里选与背景对比度更高的一个。
func bestContrast(bg, light, dark ui.Color) ui.Color {
	if contrastRatio(bg, light) >= contrastRatio(bg, dark) {
		return light
	}
	return dark
}

// contrastRatio 返回两色的 WCAG 对比度。
func contrastRatio(a, b ui.Color) float64 {
	la, lb := relativeLuminance(a), relativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}
