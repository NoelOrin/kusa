package ui

import "github.com/egoist/mygo/ui"

// 品牌名与草字印标固定不随主题、语言变化。
const brandName = "kusa"

// brandSealColor 是 kusa 的若草品牌绿，固定不随主题变化。
var brandSealColor = ui.Hex("#4a7436")

// pixelIcon 是卡片标题使用的像素小标。
type pixelIcon uint8

const (
	iconGrass pixelIcon = iota
	iconSun
	iconBlock
)

var (
	pixelGrassGlyph = []string{
		"...#...",
		".#.#.#.",
		".#.#.#.",
		"..###..",
		"...#...",
		"...#...",
		"...#...",
	}
	pixelSunGlyph = []string{
		"...#...",
		".#####.",
		"#######",
		"#######",
		"#######",
		".#####.",
		"...#...",
	}
	pixelBlockGlyph = []string{
		"#######",
		"#.....#",
		"#######",
		"#..#..#",
		"#######",
		"#######",
		"#######",
	}
	pixelSealMask = []string{
		".#########.",
		"###########",
		"###########",
		"###########",
		"###########",
		"###########",
		"###########",
		"###########",
		"###########",
		"###########",
		".#########.",
	}
	pixelSealGlyph = []string{
		"#...#...#",
		"#########",
		"#...#...#",
		"#########",
		"#.......#",
		"#########",
		"#.......#",
		"#########",
		"....#....",
	}
	pixelLetters = map[rune][]string{
		'k': {"10000", "10000", "10010", "10100", "11000", "10100", "10010"},
		'u': {"00000", "00000", "10001", "10001", "10001", "10001", "01110"},
		's': {"00000", "00000", "01111", "10000", "01110", "00001", "11110"},
		'a': {"00000", "00000", "01110", "00001", "01111", "10001", "01111"},
	}
	pixelWatermarkGlyph = []string{
		"....#....",
		"..#.#.#..",
		"..#.#.#..",
		"...#.#...",
		"...#.....",
		"...#.....",
		"...#.....",
	}
	pixelPlayGlyph = []string{
		"#....",
		"##...",
		"###..",
		"####.",
		"###..",
		"##...",
		"#....",
	}
)

// brandSeal 绘制 kusa 的像素草字印标：草绿方印内嵌白色像素「草」。
func brandSeal(c *ui.Context, size float32) ui.Element {
	return ui.Box(c).Size(size, size).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		drawPixelSeal(p, r)
	})
}

// brandWordmark 绘制像素 kusa wordmark；scale 是每个像素格的边长。
func brandWordmark(c *ui.Context, scale float32, color ui.Color) ui.Element {
	w := float32((len(brandName)*6 - 1)) * scale
	return ui.Box(c).Size(w, 7*scale).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		drawPixelText(p, r, brandName, color)
	})
}

// drawGrassMark 绘制像素草叶小标，供页面眉题、导航与页脚复用。
func drawGrassMark(p *ui.Painter, r ui.Rect, color ui.Color) {
	drawPixelBitmap(p, r, pixelGrassGlyph, color)
}

// drawPixelIcon 绘制卡片标题的像素图标。
func drawPixelIcon(p *ui.Painter, r ui.Rect, icon pixelIcon, color ui.Color) {
	var rows []string
	switch icon {
	case iconSun:
		rows = pixelSunGlyph
	case iconBlock:
		rows = pixelBlockGlyph
	default:
		rows = pixelGrassGlyph
	}
	drawPixelBitmap(p, r, rows, color)
}

// drawPixelSeal 绘制 11×11 像素草字印标。
func drawPixelSeal(p *ui.Painter, r ui.Rect) {
	cell := pixelCell(r, 11, 11)
	ox := r.X + (r.W-11*cell)/2
	oy := r.Y + (r.H-11*cell)/2
	for y, row := range pixelSealMask {
		for x, ch := range []rune(row) {
			if ch == '#' {
				p.Fill(ui.Rect{X: ox + float32(x)*cell, Y: oy + float32(y)*cell, W: cell, H: cell}, brandSealColor, 0)
			}
		}
	}
	for y, row := range pixelSealGlyph {
		for x, ch := range []rune(row) {
			if ch == '#' {
				p.Fill(ui.Rect{X: ox + float32(x+1)*cell, Y: oy + float32(y+1)*cell, W: cell, H: cell}, ui.Hex("#ffffff"), 0)
			}
		}
	}
}

// drawPixelText 用像素字模绘制 ASCII 文本。
func drawPixelText(p *ui.Painter, r ui.Rect, text string, color ui.Color) {
	const glyphW, glyphH, gap = 5, 7, 1
	runes := []rune(text)
	totalW := len(runes)*(glyphW+gap) - gap
	cell := pixelCell(r, float32(totalW), glyphH)
	ox := r.X + (r.W-float32(totalW)*cell)/2
	oy := r.Y + (r.H-float32(glyphH)*cell)/2
	for i, ch := range runes {
		rows := pixelLetters[ch]
		for y, row := range rows {
			for x, c := range []rune(row) {
				if c == '1' {
					p.Fill(ui.Rect{X: ox + float32(i*(glyphW+gap)+x)*cell, Y: oy + float32(y)*cell, W: cell, H: cell}, color, 0)
				}
			}
		}
	}
}

// drawPixelBitmap 将 '#' 位图按整数格等比居中绘制。
func drawPixelBitmap(p *ui.Painter, r ui.Rect, rows []string, color ui.Color) {
	if len(rows) == 0 || rows[0] == "" {
		return
	}
	cols, nrows := len(rows[0]), len(rows)
	cell := pixelCell(r, float32(cols), float32(nrows))
	ox := r.X + (r.W-float32(cols)*cell)/2
	oy := r.Y + (r.H-float32(nrows)*cell)/2
	for y, row := range rows {
		for x, ch := range []rune(row) {
			if ch == '#' {
				p.Fill(ui.Rect{X: ox + float32(x)*cell, Y: oy + float32(y)*cell, W: cell, H: cell}, color, 0)
			}
		}
	}
}

// pixelCell 返回整数像素格边长，保证像素图形清晰。
func pixelCell(r ui.Rect, cols, rows float32) float32 {
	cell := min(r.W/cols, r.H/rows)
	if cell >= 1 {
		return float32(int(cell))
	}
	return 1
}
