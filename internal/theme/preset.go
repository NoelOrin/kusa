package theme

// palette 是一套内置色板：一组完整的和风浅色 token。
//
// 新增色板只改 palettes；Launcher 与 Presets 都从同一份数据派生。
type palette struct {
	name, brand, hover, active string

	solid, solidHover, solidActive                    string
	border, borderSecondary                           string
	fill, fillSecondary, fillTertiary                 string
	text, textSecondary, textTertiary, textQuaternary string

	accentSoft, accentSoftHover                      string
	accentBorder                                     string
	accentFill, accentFillSecondary, accentFillLight string

	icon, iconHover string
}

// theme 展开为完整的 MyGo token 覆写表。
func (p palette) theme() Theme {
	return Theme{
		Name:  p.name,
		Base:  BaseDefault,
		Mode:  ModeLight,
		Brand: p.brand,
		Overrides: map[string]string{
			"BgBase":                "#ffffff",
			"BgLayout":              "#ffffff",
			"BgContainer":           "#ffffff",
			"BgContainerSecondary":  "#ffffff",
			"BgElevated":            "#ffffff",
			"BgSolid":               p.solid,
			"BgSolidHover":          p.solidHover,
			"BgSolidActive":         p.solidActive,
			"Border":                p.border,
			"BorderSecondary":       p.borderSecondary,
			"Fill":                  p.fill,
			"FillSecondary":         p.fillSecondary,
			"FillTertiary":          p.fillTertiary,
			"Text":                  p.text,
			"TextHeading":           p.text,
			"TextSecondary":         p.textSecondary,
			"TextTertiary":          p.textTertiary,
			"TextQuaternary":        p.textQuaternary,
			"TextPlaceholder":       p.textQuaternary,
			"Primary":               p.brand,
			"PrimaryHover":          p.hover,
			"PrimaryActive":         p.active,
			"PrimaryBg":             p.accentSoft,
			"PrimaryBgHover":        p.accentSoftHover,
			"PrimaryBorder":         p.accentBorder,
			"PrimaryBorderHover":    p.active,
			"PrimaryFill":           p.accentFill,
			"PrimaryFillSecondary":  p.accentFillSecondary,
			"PrimaryFillTertiary":   p.accentSoft,
			"PrimaryFillQuaternary": p.accentFillLight,
			"PrimaryForeground":     "#ffffff",
			"PrimaryText":           p.brand,
			"PrimaryTextHover":      p.hover,
			"PrimaryTextActive":     p.active,
			"Icon":                  p.icon,
			"IconHover":             p.iconHover,
			"Link":                  p.brand,
			"LinkHover":             p.hover,
			"LinkActive":            p.active,
			"Error":                 "#b23a2e",
		},
	}
}

// palettes 是所有内置色板，第一项是启动器默认主题（草）。
var palettes = []palette{
	{
		name: "kusa", brand: "#4a7436", hover: "#3e632d", active: "#345426",
		solid: "#e1e6d5", solidHover: "#d8dfc8", solidActive: "#cdd6ba",
		border: "#d7dec9", borderSecondary: "#e3e8d8",
		fill: "#edf1e5", fillSecondary: "#e5ebda", fillTertiary: "#f3f6ee",
		text: "#1f251b", textSecondary: "#545e4a", textTertiary: "#818b76", textQuaternary: "#98a18d",
		accentSoft: "#e3eed8", accentSoftHover: "#d5e6c5", accentBorder: "#8bad72",
		accentFill: "#a6c58c", accentFillSecondary: "#d2e2bf", accentFillLight: "#f1f7e9",
		icon: "#818b76", iconHover: "#1f251b",
	},
	{
		name: "shu", brand: "#bf3b2b", hover: "#a83224", active: "#8e281c",
		solid: "#eae2d3", solidHover: "#e2d8c6", solidActive: "#d8cbb6",
		border: "#e0d5c4", borderSecondary: "#eae1d3",
		fill: "#f3ede2", fillSecondary: "#ece4d6", fillTertiary: "#f6f0e8",
		text: "#26201c", textSecondary: "#5f544c", textTertiary: "#8f8276", textQuaternary: "#a89d90",
		accentSoft: "#f7e5e0", accentSoftHover: "#f1d7d0", accentBorder: "#c98273",
		accentFill: "#dd9d92", accentFillSecondary: "#f0d0c9", accentFillLight: "#fbf2ef",
		icon: "#8f8276", iconHover: "#26201c",
	},
	{
		name: "ai", brand: "#1f5876", hover: "#174863", active: "#12384d",
		solid: "#e8e2d5", solidHover: "#dfd8c9", solidActive: "#d4ccbb",
		border: "#ddd5c5", borderSecondary: "#e8e1d3",
		fill: "#f1ede3", fillSecondary: "#eae5d9", fillTertiary: "#f4f0e6",
		text: "#221f1a", textSecondary: "#5d564c", textTertiary: "#8d8478", textQuaternary: "#a69b8d",
		accentSoft: "#e2ebf0", accentSoftHover: "#d4e1e9", accentBorder: "#7fa3b9",
		accentFill: "#9fbfd1", accentFillSecondary: "#cfe0e9", accentFillLight: "#f0f5f8",
		icon: "#8d8478", iconHover: "#221f1a",
	},
	{
		name: "matcha", brand: "#5f7332", hover: "#50622a", active: "#425223",
		solid: "#e7e5d4", solidHover: "#dedcc9", solidActive: "#d3d1bc",
		border: "#dad8c2", borderSecondary: "#e7e5d4",
		fill: "#efeee1", fillSecondary: "#e7e5d4", fillTertiary: "#f2f1e5",
		text: "#23221b", textSecondary: "#59574a", textTertiary: "#878572", textQuaternary: "#9c9a87",
		accentSoft: "#e8edd9", accentSoftHover: "#dce4c7", accentBorder: "#93a768",
		accentFill: "#b6c48a", accentFillSecondary: "#d9e2c3", accentFillLight: "#f3f6ec",
		icon: "#878572", iconHover: "#23221b",
	},
	{
		name: "yamabuki", brand: "#96702a", hover: "#815f21", active: "#6c4f1a",
		solid: "#ebe4d4", solidHover: "#e3dbc8", solidActive: "#d8cfb9",
		border: "#e0d6c0", borderSecondary: "#eae2d2",
		fill: "#f3eddf", fillSecondary: "#ece5d5", fillTertiary: "#f6f1e4",
		text: "#262018", textSecondary: "#5f5648", textTertiary: "#8d8371", textQuaternary: "#a69b87",
		accentSoft: "#f3ead2", accentSoftHover: "#ecdfbf", accentBorder: "#c9a565",
		accentFill: "#e0c68f", accentFillSecondary: "#f0e1c2", accentFillLight: "#f9f4e8",
		icon: "#8d8371", iconHover: "#262018",
	},
	{
		name: "fuji", brand: "#6f5fa3", hover: "#5f518d", active: "#4f4376",
		solid: "#e6e2da", solidHover: "#ded9cf", solidActive: "#d3cdc1",
		border: "#ddd7cc", borderSecondary: "#e8e4db",
		fill: "#f0ede6", fillSecondary: "#e8e4db", fillTertiary: "#f3f0ea",
		text: "#221f27", textSecondary: "#59545f", textTertiary: "#87818d", textQuaternary: "#9d97a4",
		accentSoft: "#eae5f2", accentSoftHover: "#dfd7ee", accentBorder: "#a598c7",
		accentFill: "#c3b8dd", accentFillSecondary: "#e0d9ee", accentFillLight: "#f5f3f9",
		icon: "#87818d", iconHover: "#221f27",
	},
	{
		name: "sakura", brand: "#b9576d", hover: "#a1495d", active: "#8a3d4f",
		solid: "#eae3dc", solidHover: "#e2d9d1", solidActive: "#d7ccc3",
		border: "#e1d6cf", borderSecondary: "#ebe3dc",
		fill: "#f3ede8", fillSecondary: "#ece5de", fillTertiary: "#f6f0ec",
		text: "#26201f", textSecondary: "#5f5453", textTertiary: "#8f8280", textQuaternary: "#a89b98",
		accentSoft: "#f7e4e8", accentSoftHover: "#f1d5db", accentBorder: "#d391a1",
		accentFill: "#e7b4c0", accentFillSecondary: "#f3d7de", accentFillLight: "#fbf1f3",
		icon: "#8f8280", iconHover: "#26201f",
	},
	{
		name: "sumi", brand: "#3b3733", hover: "#2f2b27", active: "#23201d",
		solid: "#e3dfd6", solidHover: "#dad6cc", solidActive: "#cfcac0",
		border: "#d9d4ca", borderSecondary: "#e6e2d9",
		fill: "#efede7", fillSecondary: "#e7e4dd", fillTertiary: "#f1efe9",
		text: "#1f1c19", textSecondary: "#57524a", textTertiary: "#857f74", textQuaternary: "#9b958a",
		accentSoft: "#e8e5df", accentSoftHover: "#dddad2", accentBorder: "#a8a196",
		accentFill: "#c5c0b7", accentFillSecondary: "#e2dfd8", accentFillLight: "#f3f1ec",
		icon: "#857f74", iconHover: "#1f1c19",
	},
	{
		name: "tokiwa", brand: "#007b43", hover: "#006a39", active: "#00592f",
		solid: "#e4e6d7", solidHover: "#dbdec9", solidActive: "#d0d4bb",
		border: "#d8dac6", borderSecondary: "#e5e7d6",
		fill: "#eeefe2", fillSecondary: "#e6e8d8", fillTertiary: "#f1f1e6",
		text: "#1e221d", textSecondary: "#545a4f", textTertiary: "#818877", textQuaternary: "#979e8c",
		accentSoft: "#e0efe6", accentSoftHover: "#d2e7da", accentBorder: "#6eaa87",
		accentFill: "#9ac4ab", accentFillSecondary: "#cbe2d5", accentFillLight: "#eff7f2",
		icon: "#818877", iconHover: "#1e221d",
	},
}

// Launcher 返回启动器默认主题：纯白纸面上的若草绿色板。
func Launcher() Theme { return palettes[0].theme() }

// Presets 返回全部内置色板主题，第一项为启动器默认主题；
// 每次调用返回新的 Theme 副本，调用方可自由修改。
func Presets() []Theme {
	out := make([]Theme, 0, len(palettes))
	for _, p := range palettes {
		out = append(out, p.theme())
	}
	return out
}

// IsBuiltinName 判断 name 是否为内置主题名：中性 default 或任一预设色板。
func IsBuiltinName(name string) bool {
	if name == Default().Name {
		return true
	}
	for _, p := range palettes {
		if p.name == name {
			return true
		}
	}
	return false
}
