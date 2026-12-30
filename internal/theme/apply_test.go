package theme

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

// writePNG 生成一张最小 PNG 用于测试。
func writePNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolveWithoutBackground(t *testing.T) {
	r, err := Resolve(Default(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if r.Background != nil {
		t.Fatal("未配置背景图时 Background 应为 nil")
	}
	if r.Config == nil {
		t.Fatal("Config 不应为 nil")
	}
}

func TestResolveLoadsBackground(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "bg.png"))

	spec := Default()
	spec.Appearance.Background = "bg.png"

	r, err := Resolve(spec, dir)
	if err != nil {
		t.Fatal(err)
	}
	if r.Background == nil {
		t.Fatal("背景图应被加载")
	}
}

func TestResolveSupportsAbsolutePath(t *testing.T) {
	dir := t.TempDir()
	abs := filepath.Join(dir, "bg.png")
	writePNG(t, abs)

	spec := Default()
	spec.Appearance.Background = abs

	r, err := Resolve(spec, "/somewhere/else")
	if err != nil {
		t.Fatal(err)
	}
	if r.Background == nil {
		t.Fatal("绝对路径也应能加载")
	}
}

func TestResolveReportsMissingBackground(t *testing.T) {
	spec := Default()
	spec.Appearance.Background = "missing.png"

	if _, err := Resolve(spec, t.TempDir()); err == nil {
		t.Fatal("背景图缺失应报错")
	}
}

func TestResolveReportsUndecodableBackground(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.png")
	if err := os.WriteFile(bad, []byte("not a png"), 0o644); err != nil {
		t.Fatal(err)
	}

	spec := Default()
	spec.Appearance.Background = "bad.png"
	if _, err := Resolve(spec, dir); err == nil {
		t.Fatal("无法解码的图片应报错")
	}
}

func TestApplyWindowEnablesTransparencyForBackground(t *testing.T) {
	spec := Default()
	spec.Appearance.Background = "bg.png"

	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "bg.png"))

	r, err := Resolve(spec, dir)
	if err != nil {
		t.Fatal(err)
	}

	var opts mygo.WindowOptions
	r.ApplyWindow(&opts)
	if !opts.Transparent {
		t.Fatal("有背景图时窗口应透明")
	}
}

func TestApplyWindowMapsVibrancy(t *testing.T) {
	cases := map[Vibrancy]mygo.Vibrancy{
		VibrancyGlass:      mygo.VibrancyGlass,
		VibrancyGlassClear: mygo.VibrancyGlassClear,
		VibrancyMica:       mygo.VibrancyMica,
		VibrancyNone:       mygo.VibrancyNone,
	}
	for input, want := range cases {
		spec := Default()
		spec.Appearance.Vibrancy = input

		r, err := Resolve(spec, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		var opts mygo.WindowOptions
		r.ApplyWindow(&opts)
		if opts.Vibrancy != want {
			t.Fatalf("vibrancy %q 映射为 %q, want %q", input, opts.Vibrancy, want)
		}
	}
}

func TestApplyWindowStaysOpaqueByDefault(t *testing.T) {
	r, err := Resolve(Default(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	var opts mygo.WindowOptions
	r.ApplyWindow(&opts)
	if opts.Transparent {
		t.Fatal("默认主题不该让窗口透明")
	}
	if opts.Vibrancy != mygo.VibrancyNone {
		t.Fatalf("默认不该启用材质，得到 %q", opts.Vibrancy)
	}
}

func TestResolveNormalizesDefaults(t *testing.T) {
	r, err := Resolve(Theme{Name: "bare"}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if r.Theme.Mode != ModeSystem {
		t.Fatalf("Mode = %q, want system", r.Theme.Mode)
	}
	if r.Theme.Appearance.Opacity != 1 {
		t.Fatalf("Opacity = %v, want 1", r.Theme.Appearance.Opacity)
	}
}
