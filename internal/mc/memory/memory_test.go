package memory

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func gib(v float64) uint64 { return uint64(v * GiB) }

func TestAutoTable(t *testing.T) {
	cases := []struct {
		name     string
		total    uint64
		avail    uint64
		mods     int
		kind     Kind
		java32   bool
		allocGiB float64
		memoryMB int
	}{
		{"2GB原版", gib(2), gib(2), 0, KindVanilla, false, 1.0, 1024},
		{"4GB原版", gib(4), gib(4), 0, KindVanilla, false, 2.4, 2458},
		{"8GB原版", gib(8), gib(8), 0, KindVanilla, false, 4.8, 4915},
		{"9GB原版取整", gib(9), gib(9), 0, KindVanilla, false, 5.4, 5530},
		{"16GB原版", gib(16), gib(16), 0, KindVanilla, false, 9.6, 9830},
		{"16GB可用12GB", gib(16), gib(12), 0, KindVanilla, false, 9.6, 9830},
		{"32GB原版", gib(32), gib(32), 0, KindVanilla, false, 19.2, 19661},
		{"16GB可用4GB被上限限制", gib(16), gib(4), 0, KindVanilla, false, 2.4, 2458},
		{"16GB可用1GB触底", gib(16), gib(1), 0, KindVanilla, false, 0.5, 512},
		{"16GB可用极低取整为0", gib(16), 16 << 20, 0, KindVanilla, false, 0.5, 512},
		{"可用为0按总内存估算", gib(16), 0, 0, KindVanilla, false, 9.6, 9830},
		{"4GB原版0模组", gib(4), gib(4), 0, KindModded, false, 2.4, 2458},
		{"4GB原版35模组", gib(4), gib(4), 35, KindModded, false, 3.0, 3072},
		{"4GBOptiFine", gib(4), gib(4), 0, KindOptiFine, false, 3.0, 3072},
		{"16GB大量模组上调", gib(16), gib(16), 300, KindModded, false, 10.6, 10854},
		{"32位Java上限1GiB", gib(16), gib(16), 0, KindVanilla, true, 1.0, 1024},
		{"32位Java不突破低上限", gib(16), gib(1), 0, KindVanilla, true, 0.5, 512},
		{"极小内存不低于0.5", gib(0.5), gib(0.5), 0, KindVanilla, false, 0.5, 512},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Auto(Params{TotalBytes: tc.total, AvailableBytes: tc.avail, ModCount: tc.mods, Kind: tc.kind, Java32: tc.java32})
			if got.Fallback || got.AllocGiB != tc.allocGiB || got.MemoryMB != tc.memoryMB {
				t.Fatalf("Auto() = %+v, want alloc=%v MB=%d", got, tc.allocGiB, tc.memoryMB)
			}
			if got.AllocGiB > got.CeilingGiB+1e-9 && !tc.java32 {
				t.Fatalf("分配 %v 超过上限 %v", got.AllocGiB, got.CeilingGiB)
			}
		})
	}
}

func TestAutoDetails(t *testing.T) {
	got := Auto(Params{TotalBytes: gib(16), AvailableBytes: gib(12), ModCount: 120, Kind: KindModded})
	want := Result{
		TotalGiB: 16, AvailGiB: 12, ReserveGiB: 1.6, DemandGiB: 5.4,
		TargetGiB: 9.6, CeilingGiB: 10.4, AllocGiB: 9.6, MemoryMB: 9830,
		ModCount: 120, Kind: KindModded,
	}
	if got != want {
		t.Fatalf("Auto() = %+v, want %+v", got, want)
	}
}

func TestAutoModsRaiseTarget(t *testing.T) {
	got := Auto(Params{TotalBytes: gib(16), AvailableBytes: gib(16), ModCount: 300, Kind: KindModded})
	if got.DemandGiB != 10.6 || got.TargetGiB != 10.6 || got.AllocGiB != 10.6 || got.MemoryMB != 10854 {
		t.Fatalf("大量模组应上调目标: %+v", got)
	}
}

func TestAutoRoundsInputsToTenthGiB(t *testing.T) {
	got := Auto(Params{TotalBytes: gib(16.04), AvailableBytes: gib(12.06), Kind: KindVanilla})
	if got.TotalGiB != 16.0 || got.AvailGiB != 12.1 {
		t.Fatalf("total/avail = %v/%v, want 16.0/12.1", got.TotalGiB, got.AvailGiB)
	}
	if got.ReserveGiB != 1.6 || got.CeilingGiB != 10.5 || got.AllocGiB != 9.6 || got.MemoryMB != 9830 {
		t.Fatalf("Auto() = %+v", got)
	}
}

func TestAutoUnknownTotalFallsBack(t *testing.T) {
	got := Auto(Params{TotalBytes: 0, AvailableBytes: gib(8), ModCount: 50, Kind: KindModded, Java32: true})
	if !got.Fallback || got.MemoryMB != FallbackMemoryMB || got.AllocGiB != 0 {
		t.Fatalf("Auto() = %+v, want fallback %d MB", got, FallbackMemoryMB)
	}
	if got.ModCount != 50 || got.Kind != KindModded || !got.Java32 {
		t.Fatalf("回退结果应保留输入快照: %+v", got)
	}
}

func TestAutoNegativeModsAndUnknownKindNormalize(t *testing.T) {
	got := Auto(Params{TotalBytes: gib(4), AvailableBytes: gib(4), ModCount: -10, Kind: Kind("weird")})
	if got.Kind != KindVanilla || got.ModCount != 0 || got.MemoryMB != 2458 {
		t.Fatalf("Auto() = %+v", got)
	}
}

func TestAutoCeilingNeverExceeded(t *testing.T) {
	for _, avail := range []float64{0.1, 0.5, 1, 2, 4, 7, 12, 16} {
		got := Auto(Params{TotalBytes: gib(16), AvailableBytes: gib(avail), ModCount: 1000, Kind: KindModded})
		if got.AllocGiB > got.CeilingGiB+1e-9 {
			t.Fatalf("avail=%v: %+v 分配超过上限", avail, got)
		}
		if got.CeilingGiB > math.Max(0.5, avail-got.ReserveGiB)+1e-9 {
			t.Fatalf("avail=%v: %+v 上限计算异常", avail, got)
		}
		if got.MemoryMB != int(math.Round(got.AllocGiB*1024)) {
			t.Fatalf("avail=%v: MB 取整不一致: %+v", avail, got)
		}
	}
}

func TestCountEnabledMods(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.jar", "b.jar", "c.jar.disabled", "d.DISABLED", ".hidden.jar"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := CountEnabledMods(dir); got != 2 {
		t.Fatalf("CountEnabledMods = %d, want 2", got)
	}
	if got := CountEnabledMods(filepath.Join(dir, "missing")); got != 0 {
		t.Fatalf("不存在目录应返回 0，得到 %d", got)
	}
}

func TestResolvePolicyMatrix(t *testing.T) {
	params := Params{TotalBytes: gib(16), AvailableBytes: gib(16), ModCount: 0, Kind: KindVanilla}
	// 自动结果：16 GB 原版 -> 9.6 GiB / 9830 MB。
	cases := []struct {
		name       string
		global     GlobalPolicy
		instance   InstancePolicy
		wantMB     int
		wantSource Source
		wantAuto   bool
	}{
		{"全局自动+跟随", GlobalPolicy{Mode: GlobalModeAuto}, InstancePolicy{Mode: InstanceFollow}, 9830, SourceAuto, true},
		{"全局手动+跟随", GlobalPolicy{Mode: GlobalModeManual, ManualMB: 3072}, InstancePolicy{Mode: InstanceFollow}, 3072, SourceGlobalManual, false},
		{"全局手动被实例自动覆盖", GlobalPolicy{Mode: GlobalModeManual, ManualMB: 3072}, InstancePolicy{Mode: InstanceAuto}, 9830, SourceAuto, true},
		{"实例自定义覆盖全局自动", GlobalPolicy{Mode: GlobalModeAuto}, InstancePolicy{Mode: InstanceCustom, CustomMB: 4096}, 4096, SourceInstanceCustom, false},
		{"实例自定义覆盖全局手动", GlobalPolicy{Mode: GlobalModeManual, ManualMB: 3072}, InstancePolicy{Mode: InstanceCustom, CustomMB: 4096}, 4096, SourceInstanceCustom, false},
		{"旧实例有内存值视为自定义", GlobalPolicy{Mode: GlobalModeAuto}, InstancePolicy{Mode: "", CustomMB: 4096}, 4096, SourceInstanceCustom, false},
		{"旧实例内存为0跟随全局手动", GlobalPolicy{Mode: GlobalModeManual, ManualMB: 3072}, InstancePolicy{Mode: "", CustomMB: 0}, 3072, SourceGlobalManual, false},
		{"旧全局缺模式按自动", GlobalPolicy{Mode: ""}, InstancePolicy{Mode: InstanceFollow}, 9830, SourceAuto, true},
		{"全局手动为0回退自动", GlobalPolicy{Mode: GlobalModeManual, ManualMB: 0}, InstancePolicy{Mode: InstanceFollow}, 9830, SourceAuto, true},
		{"未知实例模式按旧语义推断", GlobalPolicy{Mode: GlobalModeAuto}, InstancePolicy{Mode: "weird", CustomMB: 4096}, 4096, SourceInstanceCustom, false},
		{"自定义缺失值回退跟随", GlobalPolicy{Mode: GlobalModeManual, ManualMB: 3072}, InstancePolicy{Mode: InstanceCustom, CustomMB: 0}, 3072, SourceGlobalManual, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Resolve(Policy{Global: tc.global, Instance: tc.instance, Auto: params})
			if got.MemoryMB != tc.wantMB || got.Source != tc.wantSource || got.AutoUsed != tc.wantAuto {
				t.Fatalf("Resolve() = %+v, want MB=%d source=%s auto=%v", got, tc.wantMB, tc.wantSource, tc.wantAuto)
			}
			if got.Auto.MemoryMB != 9830 {
				t.Fatalf("Resolve 应保留自动明细: %+v", got.Auto)
			}
		})
	}
}

func TestResolveJava32CapsAuto(t *testing.T) {
	got := Resolve(Policy{
		Global:   GlobalPolicy{Mode: GlobalModeManual, ManualMB: 3072},
		Instance: InstancePolicy{Mode: InstanceAuto},
		Auto:     Params{TotalBytes: gib(16), AvailableBytes: gib(16), Kind: KindVanilla, Java32: true},
	})
	if got.MemoryMB != 1024 || !got.AutoUsed || !got.Auto.Java32 {
		t.Fatalf("Resolve() = %+v, want 1024 MB auto", got)
	}
}
