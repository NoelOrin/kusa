package theme

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	mytheme "github.com/lobehub/lobe-mygo/pkg/theme"
)

func TestBuildDefaultMatchesLobeUI(t *testing.T) {
	cfg, err := Build(Default())
	if err != nil {
		t.Fatal(err)
	}

	light := cfg.Tokens(false)
	if light.Primary != mytheme.Light().Primary {
		t.Fatalf("默认主题不应改动 Primary: %+v", light.Primary)
	}
	if light.BgContainer != mytheme.Light().BgContainer {
		t.Fatalf("默认主题不应改动 BgContainer")
	}
}

func TestBuildBrandDerivesPrimaryFamily(t *testing.T) {
	spec := Default()
	spec.Brand = "#0559ff"

	cfg, err := Build(spec)
	if err != nil {
		t.Fatal(err)
	}

	light := cfg.Tokens(false)
	brand := ui.Hex("#0559ff")
	if light.Primary != brand {
		t.Fatalf("Primary = %+v, want brand", light.Primary)
	}
	// Hover/Active 必须与 Primary 不同，否则没有交互反馈。
	if light.PrimaryHover == light.Primary {
		t.Fatal("PrimaryHover 应不同于 Primary")
	}
	if light.PrimaryActive == light.PrimaryHover {
		t.Fatal("PrimaryActive 应不同于 PrimaryHover")
	}
	if light.PrimaryBorder != light.PrimaryHover {
		t.Fatal("PrimaryBorder 应与 Hover 一致")
	}
	if light.PrimaryText != brand {
		t.Fatal("PrimaryText 应为品牌色")
	}
}

func TestBuildBrandChoosesReadableForeground(t *testing.T) {
	darkBrand := Default()
	darkBrand.Brand = "#0b2b6b" // 深色主色
	cfg, err := Build(darkBrand)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Tokens(false).PrimaryForeground != ui.Hex("#ffffff") {
		t.Fatal("深色主色上应配白字")
	}

	lightBrand := Default()
	lightBrand.Brand = "#ffe066" // 亮黄色
	cfg, err = Build(lightBrand)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Tokens(false).PrimaryForeground != ui.Hex("#1f1f1f") {
		t.Fatal("亮色主色上应配深字")
	}
}

func TestBuildBrandAppliesToBothModes(t *testing.T) {
	spec := Default()
	spec.Brand = "#ff6600"

	cfg, err := Build(spec)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Tokens(true).Primary != ui.Hex("#ff6600") {
		t.Fatal("深色模式也应应用品牌色")
	}
}

func TestBuildOverridesByName(t *testing.T) {
	spec := Default()
	spec.Overrides = map[string]string{"BgContainer": "#101010"}

	cfg, err := Build(spec)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Tokens(false).BgContainer != ui.Hex("#101010") {
		t.Fatalf("覆写未生效: %+v", cfg.Tokens(false).BgContainer)
	}
	if dark := cfg.Tokens(true); dark.BgContainer == cfg.Tokens(false).BgContainer || relativeLuminance(dark.BgContainer) > 0.15 {
		t.Fatalf("深色应由主题派生而非沿用浅色覆写: %+v", dark.BgContainer)
	}
}

func TestBuildOverridesNonPrimaryToken(t *testing.T) {
	// 验证反射路径覆盖任意 token，而不只是常见的几个。
	spec := Default()
	spec.Overrides = map[string]string{"Purple": "#123456"}

	cfg, err := Build(spec)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Tokens(false).Purple != ui.Hex("#123456") {
		t.Fatalf("Purple = %+v", cfg.Tokens(false).Purple)
	}
}

func TestBuildRejectsUnknownToken(t *testing.T) {
	spec := Default()
	spec.Overrides = map[string]string{"NoSuchToken": "#ffffff"}

	if _, err := Build(spec); err == nil {
		t.Fatal("未知 token 应报错")
	} else if !strings.Contains(err.Error(), "NoSuchToken") {
		t.Fatalf("错误信息应指出 token 名: %v", err)
	}
}

func TestBuildRejectsBadHex(t *testing.T) {
	spec := Default()
	spec.Brand = "not-a-color"

	if _, err := Build(spec); err == nil {
		t.Fatal("非法品牌色应报错")
	}
}

func TestBuildWarmBaseDiffersFromDefault(t *testing.T) {
	warm, err := Build(Theme{Name: "warm", Base: BaseWarm})
	if err != nil {
		t.Fatal(err)
	}
	def, err := Build(Default())
	if err != nil {
		t.Fatal(err)
	}

	if warm.Tokens(false).BgContainer == def.Tokens(false).BgContainer {
		t.Fatal("warm 主题的容器色应不同于默认")
	}
	// 文字色不该被暖色主题改动。
	if warm.Tokens(false).Text != def.Tokens(false).Text {
		t.Fatal("暖色主题不应改动文字色")
	}
}

func TestBuildRejectsInvalidMode(t *testing.T) {
	if _, err := Build(Theme{Name: "x", Mode: "sepia"}); err == nil {
		t.Fatal("未知 mode 应报错")
	}
}

func TestKnownTokensCoversPurple(t *testing.T) {
	found := false
	for _, n := range KnownTokens() {
		if n == "Purple" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("KnownTokens 应包含 Purple")
	}
}

func TestBuildDarkDerivedFromTheme(t *testing.T) {
	presets := Presets()
	kusa, err := Build(presets[0])
	if err != nil {
		t.Fatal(err)
	}
	shu, err := Build(presets[1])
	if err != nil {
		t.Fatal(err)
	}
	light, dark := kusa.Tokens(false), kusa.Tokens(true)
	if light.BgBase != ui.Hex("#ffffff") {
		t.Fatalf("浅色背景应保持纯白: %+v", light.BgBase)
	}
	if relativeLuminance(dark.BgBase) > 0.1 {
		t.Fatalf("深色背景仍是亮色: %+v", dark.BgBase)
	}
	if relativeLuminance(dark.Text) < 0.6 {
		t.Fatalf("深色文字不可读: %+v", dark.Text)
	}
	if relativeLuminance(dark.Primary) < 0.12 {
		t.Fatalf("深色主色过暗: %+v", dark.Primary)
	}
	// 每套主题的深色底带自己的主色色相，而不是共用一套固定深色。
	if dark.BgBase == shu.Tokens(true).BgBase {
		t.Fatalf("不同主题的深色底不应相同: %+v", dark.BgBase)
	}
}

func TestBuildCustomThemeDerivesDarkFromOverrides(t *testing.T) {
	spec := Default()
	spec.Brand = "#123456"
	spec.Overrides = map[string]string{"BgContainer": "#f0f0f0", "Purple": "#654321"}
	cfg, err := Build(spec)
	if err != nil {
		t.Fatal(err)
	}
	light, dark := cfg.Tokens(false), cfg.Tokens(true)
	if light.BgContainer != ui.Hex("#f0f0f0") || light.Purple != ui.Hex("#654321") {
		t.Fatalf("浅色覆写未生效: %+v", light)
	}
	if dark.BgContainer == light.BgContainer || relativeLuminance(dark.BgContainer) > 0.15 {
		t.Fatalf("深色容器应由主题派生而非沿用浅色: %+v", dark.BgContainer)
	}
	if dark.Purple != ui.Hex("#654321") {
		t.Fatalf("未参与派生的自定义 token 应保留: %+v", dark.Purple)
	}
}
