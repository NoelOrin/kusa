package ui

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

const (
	// memorySliderStepMB 是最大内存滑块的步进，从最小值起按 256 MB 吸附，
	// 使 512 MB、1 GB、2 GB 等常用档位都能精确落到滑块上。
	memorySliderStepMB = 256
	// memorySliderFallbackMaxMB 是读不到物理内存时的滑块量程上限。
	memorySliderFallbackMaxMB = 16384
)

// memorySliderMaxMB 返回最大内存滑块的量程上限（MB）：
// 取物理内存向下对齐到步进后的值并限制在合法硬上限内；读不到物理内存时回退到 16 GB。
// 当前已保存的值若高于物理内存则保留到该值，避免既有配置在滑块上不可达。
func memorySliderMaxMB(totalBytes uint64, current float64) float64 {
	hi := float64(memory.MaxMemoryMB)
	if totalBytes > 0 {
		if mb := float64(totalBytes / (1 << 20)); mb < hi {
			hi = mb
		}
	} else {
		hi = memorySliderFallbackMaxMB
	}
	hi = math.Floor(hi/memorySliderStepMB) * memorySliderStepMB
	if hi < memory.MinMemoryMB {
		hi = memory.MinMemoryMB
	}
	if cur := math.Ceil(current/memorySliderStepMB) * memorySliderStepMB; cur > hi {
		hi = math.Min(memory.MaxMemoryMB, cur)
	}
	return hi
}

// memorySlider 绘制最大堆内存（-Xmx）滑块：上方显示标签与当前 MB 值，
// 下方标注量程两端，拖动或键盘方向键实时写回 *value。
func (s *State) memorySlider(c *ui.Context, labelKey i18n.Key, value *float64) {
	tk := lobetheme.TokensOf(c)
	hi := memorySliderMaxMB(s.SystemMemory.TotalBytes, *value)
	label := s.tr(labelKey)
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			uiLabel(c, label)
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("%.0f MB", *value)).FontSize(13).FontWeight(600).TextColor(tk.Primary).SingleLine()
		})
		choice.Slider(c, value, choice.SliderProps{
			Min: memory.MinMemoryMB, Max: hi, Step: memorySliderStepMB,
		}).Label(label)
		ui.Row(c).FillWidth().Children(func() {
			uiHint(c, fmt.Sprintf("%d MB", memory.MinMemoryMB))
			ui.Spacer(c)
			uiHint(c, fmt.Sprintf("%.1f GB", hi/1024))
		})
	})
}

// memorySummaryBox 在浅底信息块中汇总系统内存、当前预览分配与自动算法明细，
// 供全局设置与实例设置共用，保证两处内存预览的信息层级一致。
func (s *State) memorySummaryBox(c *ui.Context, previewText string, res memory.Resolution) {
	tk := lobetheme.TokensOf(c)
	ui.Column(c).FillWidth().Gap(3).Padding(9, 11, 9, 11).Radius(12).Background(tk.FillTertiary).Children(func() {
		if system := s.memorySystemText(res.Auto); system != "" {
			uiValue(c, system)
		}
		ui.Text(c, previewText).FontSize(11.5).FontWeight(600).TextColor(tk.Text).LineHeight(1.7)
		if res.AutoUsed {
			uiHint(c, s.autoMemoryDetail(res.Auto))
		}
	})
}
