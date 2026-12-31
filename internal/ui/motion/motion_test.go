package motion

import (
	"testing"
	"time"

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
	for name, frames := range map[string][]ui.Keyframe{"ThemeFlash": ThemeFlash()} {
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

func TestThemeFlashKeyframesFillThenHoldThenFade(t *testing.T) {
	frames := ThemeFlash()
	if frames[0].At != 0 || frames[0].Value != 0 {
		t.Fatalf("首帧应为满窗旧主色（进度 0）: %+v", frames[0])
	}
	if frames[len(frames)-1].Value != 1 {
		t.Fatalf("末帧应为完全淡出（进度 1）: %+v", frames[len(frames)-1])
	}
	filledAt := frames[1].At
	if frames[1].Value != 0.6 || filledAt <= 0 {
		t.Fatalf("第二帧应完成渐变到新主色: %+v", frames[1])
	}
	if filledAt < 500*time.Millisecond {
		t.Fatalf("原色到新色的过渡应明显慢于瞬间切换: %v", filledAt)
	}
	if frames[1].Ease == nil || frames[1].Ease(0.5) > 0.2 {
		t.Fatalf("原色到新色的过渡应为缓入快出：前半程只走少量，实际 %v", frames[1].Ease(0.5))
	}
	if frames[2].At != filledAt+ThemeFlashHold || frames[2].Value != 0.6 {
		t.Fatalf("渐变完成后应停留 %v 再淡出: %+v", ThemeFlashHold, frames[2])
	}
	last := frames[len(frames)-1]
	if hold := frames[2].At; last.At <= hold || last.Ease == nil {
		t.Fatalf("淡出段应在停留之后并有缓动: %+v", last)
	}
	if ThemeFlashFade != 75*time.Millisecond {
		t.Fatalf("ThemeFlashFade 应为 75ms: %v", ThemeFlashFade)
	}
	if fade := last.At - frames[2].At; fade != ThemeFlashFade {
		t.Fatalf("淡出时长应为 75ms: %v", fade)
	}
	if last.At < 500*time.Millisecond {
		t.Fatalf("整体时长过短，淡出会显得突兀: %v", last.At)
	}
}

func TestFlashColorAndAlpha(t *testing.T) {
	if got := FlashColorT(0); got != 0 {
		t.Fatalf("progress=0 颜色进度=%v", got)
	}
	if got := FlashColorT(0.3); got != 0.5 {
		t.Fatalf("progress=0.3 颜色进度应为 0.5，得到 %v", got)
	}
	for _, p := range []float32{0.6, 0.654321, 0.8, 1} {
		if got := FlashColorT(p); got != 1 {
			t.Fatalf("progress=%v 颜色应已是新主色，得到 %v", p, got)
		}
	}
	if FlashAlpha(0) != 1 {
		t.Fatalf("progress=0 应为满窗不透明")
	}
	if FlashAlpha(0.6) != 1 {
		t.Fatalf("progress=0.6 仍应为满窗不透明")
	}
	if a := FlashAlpha(0.8); a < 0.49 || a > 0.51 {
		t.Fatalf("progress=0.8 应约为半透明 0.5，得到 %v", a)
	}
	if FlashAlpha(1) != 0 {
		t.Fatalf("progress=1 应完全透明")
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
