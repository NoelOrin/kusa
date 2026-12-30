package theme

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	mytheme "github.com/lobehub/lobe-mygo/pkg/theme"
)

// Resolved 是一份主题渲染所需的全部产物。
//
// Config 与背景图在构建时一次算好，view 里只做应用：
// 每帧解码图片会让界面直接卡死。
type Resolved struct {
	// Theme 是原始规格。
	Theme Theme
	// Config 是 MyGo 主题配置。
	Config *mytheme.Config
	// Background 是已解码的背景图；未配置背景时为 nil。
	Background *ui.Bitmap
}

// Resolve 把主题规格解析成可渲染产物。
//
// baseDir 用于解析相对的背景图路径；背景图缺失时报错而不是静默忽略，
// 否则用户会以为配置没生效。
func Resolve(spec Theme, baseDir string) (*Resolved, error) {
	cfg, err := Build(spec)
	if err != nil {
		return nil, err
	}
	n := spec.Normalize()

	var bg *ui.Bitmap
	if n.Appearance.Background != "" {
		path := n.Appearance.Background
		if !filepath.IsAbs(path) {
			path = filepath.Join(baseDir, path)
		}
		bg, err = loadBackground(path)
		if err != nil {
			return nil, err
		}
	}

	return &Resolved{Theme: n, Config: cfg, Background: bg}, nil
}

// loadBackground 读取并解码背景图。
func loadBackground(path string) (*ui.Bitmap, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("theme: 读取背景图 %s 失败: %w", path, err)
	}

	// 用 MyGo 自带的解码器：它已注册好格式，并复用同一份字节做重烘焙。
	bg, err := ui.DecodeBitmap(data)
	if err != nil {
		return nil, fmt.Errorf("theme: 解码背景图 %s 失败: %w", path, err)
	}
	return bg, nil
}

// ApplyWindow 把外观参数写到窗口选项上。
//
// 需要背景图或毛玻璃时窗口必须透明，否则系统会先画一层不透明底，
// 底图与模糊都会被盖住。
func (r *Resolved) ApplyWindow(opts *mygo.WindowOptions) {
	a := r.Theme.Appearance.Normalize()

	needsTransparency := r.Background != nil || a.Vibrancy != VibrancyNone
	opts.Transparent = needsTransparency
	if needsTransparency {
		opts.Vibrancy = toVibrancy(a.Vibrancy)
	}
}

// toVibrancy 把外观材质映射到 MyGo 的窗口材质。
func toVibrancy(v Vibrancy) mygo.Vibrancy {
	switch v {
	case VibrancyGlass:
		return mygo.VibrancyGlass
	case VibrancyGlassClear:
		return mygo.VibrancyGlassClear
	case VibrancyMica:
		return mygo.VibrancyMica
	default:
		return mygo.VibrancyNone
	}
}
