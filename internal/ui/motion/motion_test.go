package motion

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTokensAreNonLinear(t *testing.T) {
	anims := map[string]ui.Animation{
		"Spring": Spring, "Jelly": Jelly, "TabSpring": TabSpring,
		"Color": Color, "ThemeColor": ThemeColor,
	}
	for name, a := range anims {
		if a.Spring.Duration == 0 && a.Ease == nil {
			t.Fatalf("%s 必须是弹簧或显式缓动", name)
		}
	}
	transitions := map[string]ui.ElementTransition{
		"Fade": Fade, "Theme": Theme, "ButtonFade": ButtonFade, "Grow": Grow,
		"Page": Page, "Subpage": Subpage, "Crumb": Crumb, "Progress": Progress,
	}
	for name, tr := range transitions {
		if tr.Animation == nil && tr.Ease == nil {
			t.Fatalf("%s 缺少非线性曲线", name)
		}
		if tr.ExitDuration > 0 && tr.ExitEase == nil && tr.Animation == nil && tr.Ease == nil {
			t.Fatalf("%s 出场缺少缓动", name)
		}
	}
}

func TestKeyframeSequencesAllUseEasing(t *testing.T) {
	for name, frames := range map[string][]ui.Keyframe{
		"ThemeWave": ThemeWave(), "ThemeSweep": ThemeSweep(), "CardWobble": CardWobble(),
	} {
		if len(frames) < 2 {
			t.Fatalf("%s 至少需要两帧", name)
		}
		for i, f := range frames {
			if i == 0 {
				continue
			}
			if f.Ease == nil {
				t.Fatalf("%s 第 %d 段缺少缓动（默认会变成线性）", name, i)
			}
		}
	}
}

func TestTabSpringSettlesQuicklyWithoutOscillating(t *testing.T) {
	if TabSpring.Spring.Duration != 180*1000*1000 {
		t.Fatalf("TabSpring 时长应短: %v", TabSpring.Spring.Duration)
	}
	if TabSpring.Spring.Bounce <= 0 || TabSpring.Spring.Bounce > 0.5 {
		t.Fatalf("TabSpring 应有单次轻微回弹而非反复振荡: %v", TabSpring.Spring.Bounce)
	}
}

func TestSweepGeometry(t *testing.T) {
	rad, alpha := Sweep(0, 100)
	if rad != 24 || alpha != 0.88 {
		t.Fatalf("progress=0: rad=%v alpha=%v", rad, alpha)
	}
	rad, alpha = Sweep(0.3, 100)
	if rad != 94 || alpha != 0.88 {
		t.Fatalf("progress=0.3: rad=%v alpha=%v", rad, alpha)
	}
	rad, _ = Sweep(0.6, 100)
	if rad != 164 {
		t.Fatalf("progress=0.6: rad=%v", rad)
	}
	_, alpha = Sweep(0.8, 100)
	if want := float32(0.88 * (1 - (0.8-0.55)/0.45)); alpha > want+0.001 || alpha < want-0.001 {
		t.Fatalf("progress=0.8 alpha=%v want=%v", alpha, want)
	}
	if SweepColorT(0) != 0 || SweepColorT(0.6) != 1 {
		t.Fatal("颜色进度端点错误")
	}
}

func TestMixColorEndpoints(t *testing.T) {
	from := ui.Hex("#bf3b2b")
	to := ui.Hex("#1f5876")
	if got := MixColor(from, to, 0); got != from {
		t.Fatalf("t=0 got %+v", got)
	}
	if got := MixColor(from, to, 1); got != to {
		t.Fatalf("t=1 got %+v", got)
	}
}
