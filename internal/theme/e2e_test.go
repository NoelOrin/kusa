package theme

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestEndToEndRealThemeFiles 用真实磁盘上的主题文件走完整链路。
func TestEndToEndRealThemeFiles(t *testing.T) {
	dir := t.TempDir()
	themesDir := filepath.Join(dir, DirName)
	if err := os.MkdirAll(themesDir, 0o755); err != nil {
		t.Fatal(err)
	}

	good := `{
  "name": "brand",
  "base": "warm",
  "mode": "dark",
  "brand": "#0559ff",
  "overrides": { "BgLayout": "#0a0a12", "Purple": "#7c3aed" },
  "appearance": { "opacity": 0.82, "vibrancy": "glass", "blur": 18 }
}`
	if err := os.WriteFile(filepath.Join(themesDir, "brand.json"), []byte(good), 0o644); err != nil {
		t.Fatal(err)
	}
	bad := `{ "name": "broken", "brand": "not-hex" }`
	if err := os.WriteFile(filepath.Join(themesDir, "broken.json"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}

	themes, err := Loader{Dir: themesDir}.Load()
	if err != nil {
		t.Logf("坏文件被报告（预期）: %v", err)
	}
	if len(themes) != 1 {
		t.Fatalf("应只加载 1 个好主题，得到 %d", len(themes))
	}

	spec, ok := themes["brand"]
	if !ok {
		t.Fatal("brand 主题未加载")
	}
	if spec.Base != BaseWarm || spec.Mode != ModeDark || spec.Brand != "#0559ff" {
		t.Fatalf("字段错误: %+v", spec)
	}
	if spec.Appearance.Opacity != 0.82 || spec.Appearance.Blur != 18 || spec.Appearance.Vibrancy != VibrancyGlass {
		t.Fatalf("外观字段错误: %+v", spec.Appearance)
	}

	m, err := NewManager(spec, dir)
	if err != nil {
		t.Fatal(err)
	}
	if m.Mode() != ModeDark {
		t.Fatalf("Mode = %q", m.Mode())
	}

	light := m.Current().Config.Tokens(false)
	if light.BgLayout != ui.Hex("#0a0a12") {
		t.Fatalf("BgLayout 覆写未生效: %+v", light.BgLayout)
	}
	// 深色由主题派生：表面不沿用浅色覆写，主色在深底上提亮到可读，未参与派生的覆写保持原值。
	dark := m.Current().Config.Tokens(true)
	if dark.BgLayout == light.BgLayout || relativeLuminance(dark.BgLayout) > 0.1 {
		t.Fatalf("BgLayout 深色未由主题派生: %+v", dark.BgLayout)
	}
	if dark.Purple != ui.Hex("#7c3aed") {
		t.Fatalf("Purple 覆写未生效: %+v", dark.Purple)
	}
	if relativeLuminance(dark.Primary) < 0.12 {
		t.Fatalf("品牌主色在深色下不可读: %+v", dark.Primary)
	}
}
