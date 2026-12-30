package theme

import "testing"

func TestLauncherThemeIsKusaPalette(t *testing.T) {
	spec := Launcher()
	if spec.Name != "kusa" {
		t.Fatalf("Name = %q, want kusa", spec.Name)
	}
	if spec.Mode != ModeLight {
		t.Fatalf("Mode = %q, want light", spec.Mode)
	}
	if spec.Brand != "#4a7436" {
		t.Fatalf("Brand = %q, want #4a7436", spec.Brand)
	}
	for token, want := range map[string]string{
		"Primary":       "#4a7436",
		"PrimaryHover":  "#3e632d",
		"PrimaryActive": "#345426",
		"PrimaryBg":     "#e3eed8",
		"BgBase":        "#ffffff",
		"BgContainer":   "#ffffff",
		"Text":          "#1f251b",
	} {
		if got := spec.Overrides[token]; got != want {
			t.Fatalf("overrides[%s] = %q, want %q", token, got, want)
		}
	}
	if err := spec.Validate(); err != nil {
		t.Fatalf("默认主题校验失败: %v", err)
	}
}

func TestPresetsProvideDistinctCompletePalettes(t *testing.T) {
	presets := Presets()
	if len(presets) != 9 {
		t.Fatalf("Presets = %d 套，want 9", len(presets))
	}
	if presets[0].Name != Launcher().Name || presets[0].Brand != Launcher().Brand {
		t.Fatalf("Presets[0] = %+v，应与 Launcher 一致", presets[0])
	}
	names := map[string]bool{}
	brands := map[string]bool{}
	for _, spec := range presets {
		if err := spec.Validate(); err != nil {
			t.Fatalf("%s 校验失败: %v", spec.Name, err)
		}
		if names[spec.Name] {
			t.Fatalf("主题名 %q 重复", spec.Name)
		}
		if brands[spec.Brand] {
			t.Fatalf("品牌色 %q 重复", spec.Brand)
		}
		names[spec.Name] = true
		brands[spec.Brand] = true
		if spec.Mode != ModeLight || spec.Base != BaseDefault {
			t.Fatalf("%s 应为 default/light 色板: %+v", spec.Name, spec)
		}
		if len(spec.Overrides) != 40 {
			t.Fatalf("%s 覆写 %d 个 token，want 40", spec.Name, len(spec.Overrides))
		}
		for token, value := range spec.Overrides {
			if value == "" {
				t.Fatalf("%s 的 token %s 为空", spec.Name, token)
			}
		}
		if spec.Overrides["Primary"] != spec.Brand || spec.Overrides["PrimaryText"] != spec.Brand {
			t.Fatalf("%s 的 Primary 族未跟随品牌色", spec.Name)
		}
		for _, token := range []string{"BgBase", "BgLayout", "BgContainer", "BgContainerSecondary", "BgElevated"} {
			if spec.Overrides[token] != "#ffffff" {
				t.Fatalf("%s 的 %s = %q，背景应为白色", spec.Name, token, spec.Overrides[token])
			}
		}
	}
	// 返回副本：改一份不影响下一次调用。
	presets[0].Overrides["Primary"] = "#000000"
	if got := Launcher().Overrides["Primary"]; got != "#4a7436" {
		t.Fatalf("Launcher 被外部修改污染: %s", got)
	}
}

func TestIsBuiltinName(t *testing.T) {
	for _, name := range []string{"default", "kusa", "shu", "ai", "matcha", "yamabuki", "fuji", "sakura", "sumi", "tokiwa"} {
		if !IsBuiltinName(name) {
			t.Fatalf("%q 应为内置主题名", name)
		}
	}
	for _, name := range []string{"", "custom", "shu-custom", "default2"} {
		if IsBuiltinName(name) {
			t.Fatalf("%q 不应为内置主题名", name)
		}
	}
}
