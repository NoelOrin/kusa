package theme

import "testing"

func TestAppearanceNormalizeDefaults(t *testing.T) {
	a := Appearance{}.Normalize()

	if a.Opacity != 1 {
		t.Fatalf("Opacity = %v, want 1", a.Opacity)
	}
	if a.Vibrancy != VibrancyNone {
		t.Fatalf("Vibrancy = %q, want none", a.Vibrancy)
	}
}

func TestAppearanceValidateRange(t *testing.T) {
	invalid := []Appearance{
		{Opacity: -0.1},
		{Opacity: 1.5},
		{Blur: -1},
		{Vibrancy: "frosted"},
	}
	for _, a := range invalid {
		if err := a.Validate(); err == nil {
			t.Fatalf("%+v 应被拒绝", a)
		}
	}
}

func TestAppearanceValidateAcceptsFullRange(t *testing.T) {
	valid := []Appearance{
		{Opacity: 1},
		{Opacity: 0.01},
		{Blur: 0},
		{Vibrancy: VibrancyGlass},
		{Vibrancy: VibrancyMica},
	}
	for _, a := range valid {
		if err := a.Validate(); err != nil {
			t.Fatalf("%+v 应合法: %v", a, err)
		}
	}
}

func TestBlurSigmaConvertsCSSRadius(t *testing.T) {
	cases := map[int]float32{
		0:  0,
		3:  1,
		15: 5,
		30: 10,
	}
	for blur, want := range cases {
		got := Appearance{Blur: blur}.BlurSigma()
		if got != want {
			t.Fatalf("Blur=%d -> sigma %v, want %v", blur, got, want)
		}
	}
}

func TestBlurSigmaNeverNegative(t *testing.T) {
	if got := (Appearance{Blur: -5}).BlurSigma(); got != 0 {
		t.Fatalf("负值应归一为 0，得到 %v", got)
	}
}

func TestVibranciesListed(t *testing.T) {
	got := Vibrancies()
	if len(got) != 4 {
		t.Fatalf("应有 4 种材质，得到 %v", got)
	}
}
