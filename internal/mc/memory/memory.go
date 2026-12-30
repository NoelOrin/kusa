// Package memory 计算 Minecraft 实例的堆内存分配。
//
// 自动算法以物理总内存和当前可用内存为输入，结合实例启用的模组数量与加载器档位，
// 在保证不超过可用内存减预留、且不超过总内存 80% 的前提下尽量给出宽松的堆大小。
// 手动模式与实例方案的合并也在这里完成，保证 UI 预览与启动参数使用同一套策略。
package memory

import (
	"math"
	"os"
	"strings"

	"github.com/NoelOrin/kusa/internal/config"
)

const (
	// GiB 是 1 GiB 的字节数。
	GiB = float64(1 << 30)
	// FallbackMemoryMB 是系统内存未知时的自动回退值。
	FallbackMemoryMB = 2048
	// MinMemoryMB 与 MaxMemoryMB 是手动/自定义内存的合法范围。
	MinMemoryMB = config.MinMemoryMB
	MaxMemoryMB = config.MaxMemoryMB
	// GlobalModeAuto 与 GlobalModeManual 是全局内存模式取值。
	GlobalModeAuto   = config.MemoryModeAuto
	GlobalModeManual = config.MemoryModeManual
)

// 实例级内存方案取值。
const (
	// InstanceFollow 跟随全局内存设置。
	InstanceFollow = "follow"
	// InstanceAuto 独立按自动算法计算。
	InstanceAuto = "auto"
	// InstanceCustom 使用实例自定义内存值。
	InstanceCustom = "custom"
)

// Kind 是决定自动内存需求的实例档位。
type Kind string

const (
	// KindModded 表示安装了模组加载器。
	KindModded Kind = "modded"
	// KindOptiFine 表示仅 OptiFine 而无模组加载器。
	KindOptiFine Kind = "optifine"
	// KindVanilla 表示原版。
	KindVanilla Kind = "vanilla"
)

// NormalizeKind 把未知档位归为原版。
func NormalizeKind(k Kind) Kind {
	switch k {
	case KindModded, KindOptiFine, KindVanilla:
		return k
	default:
		return KindVanilla
	}
}

// CountEnabledMods 统计 mods 目录中启用的 mod 文件数。
//
// 只计普通文件，忽略隐藏文件与 *.disabled；目录不存在时返回 0。
func CountEnabledMods(modsDir string) int {
	entries, err := os.ReadDir(modsDir)
	if err != nil {
		return 0
	}
	n := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || strings.HasSuffix(strings.ToLower(name), ".disabled") {
			continue
		}
		n++
	}
	return n
}

// Params 是自动内存算法的输入。
type Params struct {
	// TotalBytes 是物理总内存；0 表示未知。
	TotalBytes uint64
	// AvailableBytes 是当前可用物理内存；0 表示无法取得，按总内存估算。
	AvailableBytes uint64
	// ModCount 是实例 mods 目录中启用的 mod 文件数。
	ModCount int
	// Kind 是实例档位。
	Kind Kind
	// Java32 表示使用 32 位 Java，自动结果上限为 1 GiB。
	Java32 bool
}

// Result 是自动内存计算结果与展示明细。
type Result struct {
	// TotalGiB 是物理总内存（0.1 GiB 精度）。
	TotalGiB float64
	// AvailGiB 是可用物理内存（0.1 GiB 精度）。
	AvailGiB float64
	// ReserveGiB 是为系统预留的内存。
	ReserveGiB float64
	// DemandGiB 是按档位与模组数量估算的需求。
	DemandGiB float64
	// TargetGiB 是期望分配值（至少为总内存 60%）。
	TargetGiB float64
	// CeilingGiB 是可用内存与总内存 80% 共同决定的上限。
	CeilingGiB float64
	// AllocGiB 是最终分配（GiB，0.1 精度）。
	AllocGiB float64
	// MemoryMB 是传给 JVM 的 -Xmx 值。
	MemoryMB int
	// Fallback 表示因总内存未知回退到固定值。
	Fallback bool
	// ModCount、Kind、Java32 是本次计算的输入快照。
	ModCount int
	Kind     Kind
	Java32   bool
}

// Auto 按更激进的内存算法计算自动分配结果。
//
// 计算步骤：
//  1. total/avail 四舍五入到 0.1 GiB；
//  2. reserve = max(1.0, total*0.10)，ceilingAvail = max(0.5, avail-reserve)，
//     ceilingTotal = total*0.80，ceiling = max(0.5, min(ceilingTotal, ceilingAvail))；
//  3. demand 按档位（modded = 2 + mods/35，optifine = 3，vanilla = 2）计算，
//     target = max(demand, total*0.60)；
//  4. alloc 夹在 [0.75, ceiling]（ceiling < 0.75 时取 ceiling），32 位 Java 再压到 1 GiB；
//  5. 最终 MB = round(alloc * 1024)。
func Auto(p Params) Result {
	kind := NormalizeKind(p.Kind)
	modCount := p.ModCount
	if modCount < 0 {
		modCount = 0
	}
	res := Result{ModCount: modCount, Kind: kind, Java32: p.Java32}
	if p.TotalBytes == 0 {
		res.Fallback = true
		res.MemoryMB = FallbackMemoryMB
		return res
	}

	total := round1(float64(p.TotalBytes) / GiB)
	avail := total
	if p.AvailableBytes > 0 {
		avail = round1(float64(p.AvailableBytes) / GiB)
	}
	res.TotalGiB = total
	res.AvailGiB = avail
	res.ReserveGiB = round1(math.Max(1.0, total*0.10))
	ceilingAvail := math.Max(0.5, avail-res.ReserveGiB)
	res.CeilingGiB = round1(math.Min(total*0.80, ceilingAvail))
	if res.CeilingGiB < 0.5 {
		res.CeilingGiB = 0.5
	}

	var demand float64
	switch kind {
	case KindModded:
		demand = 2.0 + float64(modCount)/35.0
	case KindOptiFine:
		demand = 3.0
	default:
		demand = 2.0
	}
	res.DemandGiB = round1(demand)
	res.TargetGiB = round1(math.Max(demand, total*0.60))

	alloc := res.TargetGiB
	if alloc < 0.75 {
		alloc = 0.75
	}
	if alloc > res.CeilingGiB {
		alloc = res.CeilingGiB
	}
	if alloc < 0.5 {
		alloc = 0.5
	}
	if p.Java32 && alloc > 1.0 {
		alloc = 1.0
	}
	res.AllocGiB = round1(alloc)
	res.MemoryMB = int(math.Round(res.AllocGiB * 1024))
	return res
}

// round1 四舍五入到 0.1。
func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

// GlobalPolicy 是全局内存设置。
type GlobalPolicy struct {
	// Mode 是 auto 或 manual；空值按 auto 处理。
	Mode string
	// ManualMB 是手动模式内存。
	ManualMB int
}

// InstancePolicy 是实例级内存方案。
type InstancePolicy struct {
	// Mode 是 follow/auto/custom；空值按 CustomMB 推断旧语义。
	Mode string
	// CustomMB 是自定义内存。
	CustomMB int
}

// Policy 是合并全局、实例与自动算法输入所需的全部信息。
type Policy struct {
	Global   GlobalPolicy
	Instance InstancePolicy
	Auto     Params
}

// Source 标记最终内存的来源。
type Source string

const (
	// SourceAuto 表示来自自动算法。
	SourceAuto Source = "auto"
	// SourceGlobalManual 表示来自全局手动内存。
	SourceGlobalManual Source = "global-manual"
	// SourceInstanceCustom 表示来自实例自定义内存。
	SourceInstanceCustom Source = "instance-custom"
)

// Resolution 是策略合并后的最终内存与自动计算明细。
type Resolution struct {
	// MemoryMB 是最终传给 JVM 的 -Xmx 值。
	MemoryMB int
	// Source 是最终值来源。
	Source Source
	// Auto 是本次自动算法结果（即使用户选择手动也保留，供预览）。
	Auto Result
	// AutoUsed 表示最终值来自自动算法。
	AutoUsed bool
}

// Resolve 合并全局与实例内存策略。
//
// 优先级：实例自定义 > 实例自动 > 全局手动 > 全局自动。
// 实例旧数据缺少模式字段时：CustomMB > 0 视为自定义，否则跟随全局。
func Resolve(policy Policy) Resolution {
	auto := Auto(policy.Auto)
	instMode := policy.Instance.Mode
	switch instMode {
	case InstanceFollow, InstanceAuto, InstanceCustom:
	default:
		if policy.Instance.CustomMB > 0 {
			instMode = InstanceCustom
		} else {
			instMode = InstanceFollow
		}
	}
	if instMode == InstanceCustom {
		if policy.Instance.CustomMB > 0 {
			return Resolution{MemoryMB: policy.Instance.CustomMB, Source: SourceInstanceCustom, Auto: auto}
		}
		instMode = InstanceFollow
	}
	if instMode == InstanceAuto {
		return Resolution{MemoryMB: auto.MemoryMB, Source: SourceAuto, Auto: auto, AutoUsed: true}
	}
	mode := policy.Global.Mode
	if mode == "" {
		mode = GlobalModeAuto
	}
	if mode == GlobalModeManual && policy.Global.ManualMB > 0 {
		return Resolution{MemoryMB: policy.Global.ManualMB, Source: SourceGlobalManual, Auto: auto}
	}
	return Resolution{MemoryMB: auto.MemoryMB, Source: SourceAuto, Auto: auto, AutoUsed: true}
}
