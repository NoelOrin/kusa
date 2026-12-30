// Package motion 集中 kusa 的界面动效定义：弹簧与缓动 token、按压/悬停液体动效、
// 关键帧序列与主题切换的扫过参数。页面只引用这里的定义，不自行编写线性动画。
package motion

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// 动效 token：统一时长与曲线。
// 整体基调是「液体」：位移与缩放走带回弹的弹簧，颜色与进度走柔长的缓动。
var (
	// Spring 是按钮、胶囊与卡片高度使用的回弹弹簧。
	Spring = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.3}}
	// Jelly 是导航胶囊滑动使用的果冻弹簧，回弹更明显。
	Jelly = ui.Animation{Spring: ui.SpringOptions{Duration: 560 * time.Millisecond, Bounce: 0.34}}
	// TabSpring 是侧栏一级标签收缩与悬停放大的弹簧：快速到位、单次轻微过冲后立即收敛，
	// 不做往返振荡。阻尼弹簧本身是非线性运动，缓出尾段自然收束。
	TabSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 180 * time.Millisecond, Bounce: 0.4}}
	// Color 是文字颜色在悬停与选中之间的缓动。
	Color = ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseInOut}
	// ThemeColor 是主题切换时主色、标题与圆点颜色的慢渐变。
	ThemeColor = ui.Animation{Duration: 480 * time.Millisecond, Ease: ui.EaseInOut}
	// Fade 是可交互控件的颜色过渡（悬停、选中）。
	Fade = ui.ElementTransition{Duration: 200 * time.Millisecond, Ease: ui.EaseOut, Colors: true}
	// Theme 是主题切换时卡片与主题色块的颜色过渡。
	Theme = ui.ElementTransition{Duration: 520 * time.Millisecond, Ease: ui.EaseInOut, Colors: true}
	// ButtonFade 是通用按钮的悬停与主题色颜色过渡。
	ButtonFade = ui.ElementTransition{Duration: 300 * time.Millisecond, Ease: ui.EaseInOut, Colors: true}
	// Grow 是卡片高度变化与主题色块的弹簧过渡。
	Grow = ui.ElementTransition{Animation: &Spring, Colors: true, Height: true}
	// Page 是页面切换时内容区的进出场：新页带轻微缩放与上移弹入，旧页快速淡出。
	Page = ui.ElementTransition{
		Animation:    &ui.Animation{Spring: ui.SpringOptions{Duration: 440 * time.Millisecond, Bounce: 0.22}},
		ExitDuration: 80 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{Y: 14, Scale: 0.985, Opacity: 0},
		Exit:         &ui.Motion{Y: -10, Opacity: 0},
		AfterExits:   true,
	}
	// Subpage 是侧栏子页目录切换时的滑入淡出。
	Subpage = ui.ElementTransition{
		Duration:     220 * time.Millisecond,
		Ease:         ui.EaseOut,
		ExitDuration: 80 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{X: -10, Opacity: 0},
		Exit:         &ui.Motion{X: -6, Opacity: 0},
		AfterExits:   true,
	}
	// Crumb 是标题栏路径胶囊切换时的小幅纵向滑动。
	Crumb = ui.ElementTransition{
		Duration:     200 * time.Millisecond,
		Ease:         ui.EaseOut,
		ExitDuration: 70 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{Y: -5, Opacity: 0},
		Exit:         &ui.Motion{Y: 5, Opacity: 0},
		AfterExits:   true,
	}
	// Progress 是进度条宽度的弹性过渡。
	Progress = ui.ElementTransition{
		Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 460 * time.Millisecond, Bounce: 0.12}},
		Width:     true,
		Colors:    true,
	}
)

// Pressable 给按钮加悬停上浮、放大与按下缩小的弹簧微动效。
func Pressable(b ui.Element) ui.Element {
	return Liquid(b, ui.Pose{})
}

// Liquid 以 rest 为静止姿态，叠加悬停与按压的弹簧变化，让控件有液体般的回弹。
func Liquid(b ui.Element, rest ui.Pose) ui.Element {
	pose := rest
	if b.Hovered() {
		pose.Y -= 1.5
		if pose.Scale == 0 {
			pose.Scale = 1.02
		}
	}
	if b.Pressed() {
		pose.Y = 0
		pose.Scale = 0.93
	}
	return b.AnimatePose(pose, Spring)
}

// ThemeWave 返回主题切换时内容区下沉回稳的关键帧。
func ThemeWave() []ui.Keyframe {
	return []ui.Keyframe{
		{At: 0, Value: 0},
		{At: 90 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
		{At: 170 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
		{At: 280 * time.Millisecond, Value: -0.28, Ease: ui.EaseInOut},
		{At: 440 * time.Millisecond, Value: 0, Ease: ui.EaseInOut},
	}
}

// ThemeSweep 返回主题切换时实心圆扫过的进度关键帧：快速扫开、末段减速。
func ThemeSweep() []ui.Keyframe {
	return []ui.Keyframe{
		{At: 0, Value: 0},
		{At: 760 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
	}
}

// CardWobble 返回主题切换时启动卡上浮轻晃的关键帧。
func CardWobble() []ui.Keyframe {
	return []ui.Keyframe{
		{At: 0, Value: 0, Ease: ui.EaseOut},
		{At: 140 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
		{At: 300 * time.Millisecond, Value: -0.3, Ease: ui.EaseInOut},
		{At: 480 * time.Millisecond, Value: 0, Ease: ui.EaseInOut},
	}
}

// Sweep 返回主题切换实心圆在给定进度下的半径与不透明度。
func Sweep(progress, maxR float32) (radius, alpha float32) {
	grow := min(progress/0.6, 1)
	radius = 24 + grow*(maxR+40)
	alpha = 0.88
	if progress > 0.55 {
		alpha *= 1 - (progress-0.55)/0.45
	}
	return radius, alpha
}

// SweepColorT 返回扫过时颜色渐变的进度（缓入缓出）。
func SweepColorT(progress float32) float32 {
	return ui.EaseInOut(min(progress/0.6, 1))
}

// MixColor 按 t 在两个不透明颜色之间插值，用于补间元素的颜色渐变。
func MixColor(from, to ui.Color, t float32) ui.Color {
	lerp := func(a, b uint8) uint8 {
		return uint8(float32(a) + (float32(b)-float32(a))*t + 0.5)
	}
	return ui.RGBA(lerp(from.R, to.R), lerp(from.G, to.G), lerp(from.B, to.B), 1)
}
