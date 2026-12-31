package ui

import (
	"bytes"
	"context"
	"image"
	_ "image/png"

	"github.com/egoist/mygo/ui"
)

// ensureSkinPreview 为皮肤卡片按需拉取并解码纹理，供等距 3D 预览使用。
func (s *State) ensureSkinPreview(id string) {
	if id == "" || s.Commands.GetAccountSkinImage == nil {
		return
	}
	if s.skinPreviewFor == id || s.skinPreviewLoading {
		return
	}
	s.skinPreviewFor = id
	s.skinPreviewLoading = true
	s.skinPreviewImage = nil
	s.spawn(func(ctx context.Context) error {
		data, err := s.Commands.GetAccountSkinImage(ctx, id)
		if err != nil {
			return err
		}
		img, _, derr := image.Decode(bytes.NewReader(data))
		if derr != nil {
			return derr
		}
		s.skinPreviewImage = img
		return nil
	}, func(err error) {
		s.skinPreviewLoading = false
		if err != nil {
			s.skinPreviewImage = nil
		}
	})
}

// skinPreviewSize 是 3D 皮肤预览框的尺寸。
const (
	skinPreviewW float32 = 148
	skinPreviewH float32 = 168
)

// drawSkinIsometric 在框内用等距投影绘制方块角色（头、躯干、双臂、双腿），
// 每个面取皮肤纹理对应区域的均值色做平面着色。
func drawSkinIsometric(p *ui.Painter, r ui.Rect, img image.Image, slim bool) {
	scale := 1
	if img != nil {
		if b := img.Bounds(); b.Dx() >= 128 {
			scale = b.Dx() / 64
		}
	}
	fallback := ui.RGBA(128, 128, 128, 0.85)
	avg := func(x0, y0, x1, y1 int) ui.Color {
		if img == nil {
			return fallback
		}
		return avgSkinColor(img, x0*scale, y0*scale, x1*scale, y1*scale, fallback)
	}
	headFront, headSide, headTop := avg(8, 8, 16, 16), avg(0, 8, 8, 16), avg(8, 0, 16, 8)
	bodyFront, bodySide, bodyTop := avg(20, 20, 28, 32), avg(16, 20, 20, 32), avg(20, 16, 28, 20)
	armFront, armSide := avg(44, 20, 48, 32), avg(40, 20, 44, 32)
	legFront, legSide := avg(4, 20, 8, 32), avg(0, 20, 4, 32)

	const unit = 40.0
	s := r.H / unit
	ox := r.X + r.W/2
	oy := r.Y + 36*s
	proj := func(x, y, z float32) [2]float32 {
		return [2]float32{ox + (x-y)*0.8660254*s, oy + ((x+y)*0.5-z)*s}
	}
	box := func(minX, minY, minZ, w, d, h float32, front, side, top ui.Color) {
		tl := proj(minX, minY, minZ+h)
		tr := proj(minX+w, minY, minZ+h)
		br := proj(minX+w, minY, minZ)
		bl := proj(minX, minY, minZ)
		fillPoly(p, [][2]float32{bl, br, tr, tl}, front)
		rtr := proj(minX+w, minY, minZ+h)
		rbr := proj(minX+w, minY, minZ)
		fr := proj(minX+w, minY+d, minZ)
		ftr := proj(minX+w, minY+d, minZ+h)
		fillPoly(p, [][2]float32{rbr, fr, ftr, rtr}, side)
		ttl := proj(minX, minY, minZ+h)
		tbl := proj(minX, minY+d, minZ+h)
		tbr := proj(minX+w, minY+d, minZ+h)
		ttr := proj(minX+w, minY, minZ+h)
		fillPoly(p, [][2]float32{ttl, ttr, tbr, tbl}, top)
	}

	armW := float32(4)
	if slim {
		armW = 3
	}
	// 先画后侧：左腿、右腿、左臂，再画躯干、右臂与头。
	box(-4, -2, 0, 4, 4, 12, legFront, legSide, legSide)
	box(0, -2, 0, 4, 4, 12, legFront, legSide, legSide)
	box(-4-armW, -2, 12, armW, 4, 12, armFront, armSide, armSide)
	box(-4, -2, 12, 8, 4, 12, bodyFront, bodySide, bodyTop)
	box(4, -2, 12, armW, 4, 12, armFront, armSide, armSide)
	box(-4, -4, 24, 8, 8, 8, headFront, headSide, headTop)
}

// fillPoly 用路径填充一个多边形。
func fillPoly(p *ui.Painter, pts [][2]float32, c ui.Color) {
	if len(pts) < 3 {
		return
	}
	var path ui.Path
	path.MoveTo(pts[0][0], pts[0][1])
	for _, pt := range pts[1:] {
		path.LineTo(pt[0], pt[1])
	}
	path.Close()
	p.FillPath(&path, c)
}

// avgSkinColor 计算纹理矩形区域的平均颜色；全透明时返回 fallback。
func avgSkinColor(img image.Image, x0, y0, x1, y1 int, fallback ui.Color) ui.Color {
	b := img.Bounds()
	var r, g, bl, a, n uint64
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if x < b.Min.X || y < b.Min.Y || x >= b.Max.X || y >= b.Max.Y {
				continue
			}
			cr, cg, cb, ca := img.At(x, y).RGBA()
			if ca == 0 {
				continue
			}
			r += uint64(cr >> 8)
			g += uint64(cg >> 8)
			bl += uint64(cb >> 8)
			a += uint64(ca >> 8)
			n++
		}
	}
	if n == 0 {
		return fallback
	}
	return ui.RGB(uint8(r/n), uint8(g/n), uint8(bl/n))
}
