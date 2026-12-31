package app

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/mc/instance"
	"github.com/NoelOrin/kusa/internal/mc/memory"
	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/ui"
)

func TestModKindForVersion(t *testing.T) {
	cases := map[string]memory.Kind{
		"1.20.4":                               memory.KindVanilla,
		"fabric-loader-0.15.11-1.20.4":         memory.KindModded,
		"legacy-fabric-loader-0.15.11-1.12.2":  memory.KindModded,
		"1.20.4-forge-47.2.0":                  memory.KindModded,
		"neoforge-21.1.1":                      memory.KindModded,
		"quilt-loader-0.26.0-1.20.4":           memory.KindModded,
		"1.20.4-LiteLoader":                    memory.KindModded,
		"labymod-4.0.0-1.20.4":                 memory.KindModded,
		"1.20.4-OptiFine_HD_U_I7":              memory.KindOptiFine,
		"1.20.4-OptiFine_HD_U_I7-forge-47.2.0": memory.KindModded,
	}
	for versionID, want := range cases {
		if got := modKindForVersion(versionID); got != want {
			t.Fatalf("modKindForVersion(%q) = %q, want %q", versionID, got, want)
		}
	}
}

func TestResolveLaunchMemoryPolicies(t *testing.T) {
	mem := platform.MemoryInfo{TotalBytes: 16 << 30, AvailableBytes: 12 << 30}
	base := func() config.Launcher {
		cfg := config.Default()
		cfg.Launch.MemoryMode = config.MemoryModeAuto
		cfg.Launch.MemoryMB = 2048
		return cfg
	}
	cases := []struct {
		name   string
		cfg    func() config.Launcher
		inst   instance.Instance
		mem    platform.MemoryInfo
		bits   int
		wantMB int
		source memory.Source
	}{
		{
			name: "默认自动",
			cfg:  base,
			inst: instance.Instance{Name: "a", VersionID: "1.20.4"},
			mem:  mem, wantMB: 9830, source: memory.SourceAuto,
		},
		{
			name: "全局手动跟随",
			cfg: func() config.Launcher {
				cfg := base()
				cfg.Launch.MemoryMode = config.MemoryModeManual
				cfg.Launch.MemoryMB = 3072
				return cfg
			},
			inst: instance.Instance{Name: "a", VersionID: "1.20.4", MemoryMode: memory.InstanceFollow},
			mem:  mem, wantMB: 3072, source: memory.SourceGlobalManual,
		},
		{
			name: "实例自动覆盖全局手动",
			cfg: func() config.Launcher {
				cfg := base()
				cfg.Launch.MemoryMode = config.MemoryModeManual
				cfg.Launch.MemoryMB = 3072
				return cfg
			},
			inst: instance.Instance{Name: "a", VersionID: "1.20.4", MemoryMode: memory.InstanceAuto},
			mem:  mem, wantMB: 9830, source: memory.SourceAuto,
		},
		{
			name: "实例自定义覆盖全局手动",
			cfg: func() config.Launcher {
				cfg := base()
				cfg.Launch.MemoryMode = config.MemoryModeManual
				cfg.Launch.MemoryMB = 3072
				return cfg
			},
			inst: instance.Instance{Name: "a", VersionID: "1.20.4", MemoryMode: memory.InstanceCustom, MemoryMB: 4096},
			mem:  mem, wantMB: 4096, source: memory.SourceInstanceCustom,
		},
		{
			name: "旧实例非零内存视为自定义",
			cfg:  base,
			inst: instance.Instance{Name: "a", VersionID: "1.20.4", MemoryMB: 4096},
			mem:  mem, wantMB: 4096, source: memory.SourceInstanceCustom,
		},
		{
			name: "旧实例内存0跟随全局手动",
			cfg: func() config.Launcher {
				cfg := base()
				cfg.Launch.MemoryMode = config.MemoryModeManual
				cfg.Launch.MemoryMB = 3072
				return cfg
			},
			inst: instance.Instance{Name: "a", VersionID: "1.20.4"},
			mem:  mem, wantMB: 3072, source: memory.SourceGlobalManual,
		},
		{
			name: "OptiFine档位",
			cfg:  base,
			inst: instance.Instance{Name: "a", VersionID: "1.20.4-OptiFine_HD_U_I7"},
			mem:  platform.MemoryInfo{TotalBytes: 4 << 30, AvailableBytes: 4 << 30}, wantMB: 3072, source: memory.SourceAuto,
		},
		{
			name: "32位Java上限",
			cfg:  base,
			inst: instance.Instance{Name: "a", VersionID: "1.20.4"},
			mem:  mem, bits: 32, wantMB: 1024, source: memory.SourceAuto,
		},
		{
			name: "系统内存未知回退",
			cfg:  base,
			inst: instance.Instance{Name: "a", VersionID: "1.20.4"},
			mem:  platform.MemoryInfo{}, wantMB: memory.FallbackMemoryMB, source: memory.SourceAuto,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveLaunchMemory(tc.cfg(), tc.inst, "", tc.mem, tc.bits)
			if got.MemoryMB != tc.wantMB || got.Source != tc.source {
				t.Fatalf("resolveLaunchMemory = %+v, want MB=%d source=%s", got, tc.wantMB, tc.source)
			}
		})
	}
}

func TestResolveLaunchMemoryCountsEnabledMods(t *testing.T) {
	modsDir := t.TempDir()
	for i := 0; i < 300; i++ {
		if err := os.WriteFile(filepath.Join(modsDir, "mod-"+strconv.Itoa(i)+".jar"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 5; i++ {
		if err := os.WriteFile(filepath.Join(modsDir, "disabled-"+strconv.Itoa(i)+".jar.disabled"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Default()
	inst := instance.Instance{Name: "a", VersionID: "fabric-loader-0.15.11-1.20.4"}
	got := resolveLaunchMemory(cfg, inst, modsDir, platform.MemoryInfo{TotalBytes: 16 << 30, AvailableBytes: 16 << 30}, 0)
	if got.MemoryMB != 10854 || got.Auto.ModCount != 300 || got.Auto.Kind != memory.KindModded {
		t.Fatalf("大量模组结果 = %+v", got)
	}
}

func TestRefreshInstancesProvidesMemoryPreviewData(t *testing.T) {
	a, fake := newTestApp(t)
	fake.memory = platform.MemoryInfo{TotalBytes: 16 << 30, AvailableBytes: 12 << 30}
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	ctx := context.Background()
	if err := a.Commands.CreateInstance(ctx, "station", "fabric-loader-0.15.11-1.20.4"); err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	modsDir := filepath.Join(a.InstancesDir, "station", "mods")
	for _, name := range []string{"a.jar", "b.jar", "c.jar.disabled"} {
		if err := os.WriteFile(filepath.Join(modsDir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.refreshInstances(ctx); err != nil {
		t.Fatal(err)
	}
	if a.UI.SystemMemory.TotalBytes != 16<<30 || a.UI.SystemMemory.AvailableBytes != 12<<30 {
		t.Fatalf("SystemMemory = %+v", a.UI.SystemMemory)
	}
	view := a.UI.Instances[0]
	if view.ModCount != 2 || view.ModKind != string(memory.KindModded) || view.MemoryMode != memory.InstanceFollow {
		t.Fatalf("实例预览数据 = %+v", view)
	}
}

func TestCmdLaunchUsesResolvedMemory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("使用 shell 脚本模拟 java")
	}
	a, fake := newTestApp(t)
	fake.memory = platform.MemoryInfo{TotalBytes: 16 << 30, AvailableBytes: 12 << 30}
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	versionDir := filepath.Join(a.Root, "versions", "1.20.4")
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(versionDir, "1.20.4.json"), []byte(`{"id":"1.20.4","gameVersion":"1.20.4","mainClass":"net.minecraft.client.main.Main"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	toolsDir := t.TempDir()
	argsFile := filepath.Join(toolsDir, "args.txt")
	fakeJava := filepath.Join(toolsDir, "java")
	script := "#!/bin/sh\nif [ \"$1\" = \"-version\" ]; then echo 'openjdk version \"17.0.9\"' >&2; exit 0; fi\nprintf '%s\\n' \"$@\" > " + argsFile + "\nexit 0\n"
	if err := os.WriteFile(fakeJava, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	view := settingsViewFromConfig(a.Config)
	view.JavaPath = fakeJava
	view.MemoryMode = config.MemoryModeManual
	view.DefaultMemoryMB = 3072
	if err := a.cmdSaveSettings(ctx, view); err != nil {
		t.Fatalf("cmdSaveSettings: %v", err)
	}
	if err := a.Commands.CreateInstance(ctx, "station", "1.20.4"); err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	waitArgs := func() string {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if b, err := os.ReadFile(argsFile); err == nil && len(b) > 0 {
				return strings.Join(strings.Fields(string(b)), " ")
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("等待 java 参数超时")
		return ""
	}
	launchAndWait := func() string {
		t.Helper()
		if err := os.Remove(argsFile); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if err := a.Commands.Launch(ctx, "station"); err != nil {
			t.Fatalf("Launch: %v", err)
		}
		return waitArgs()
	}
	// 实例默认跟随全局手动值。
	if got := launchAndWait(); !strings.Contains(got, "-Xmx3072M") {
		t.Fatalf("全局手动内存未生效: %s", got)
	}
	// 实例自定义覆盖全局手动。
	if err := a.cmdSaveInstance(ctx, ui.InstanceSettingsView{Name: "station", VersionID: "1.20.4", Isolated: true, MemoryMode: memory.InstanceCustom, MemoryMB: 4096}); err != nil {
		t.Fatalf("cmdSaveInstance custom: %v", err)
	}
	if got := launchAndWait(); !strings.Contains(got, "-Xmx4096M") {
		t.Fatalf("实例自定义内存未生效: %s", got)
	}
	// 实例自动覆盖全局手动，16GB/12GB 原版自动结果为 9.6GiB=9830MB。
	if err := a.cmdSaveInstance(ctx, ui.InstanceSettingsView{Name: "station", VersionID: "1.20.4", Isolated: true, MemoryMode: memory.InstanceAuto}); err != nil {
		t.Fatalf("cmdSaveInstance auto: %v", err)
	}
	if got := launchAndWait(); !strings.Contains(got, "-Xmx9830M") {
		t.Fatalf("实例自动内存未生效: %s", got)
	}
}

func TestSaveSettingsRejectsInvalidManualMemory(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	for _, mb := range []int{0, memory.MinMemoryMB - 1, memory.MaxMemoryMB + 1} {
		view := settingsViewFromConfig(a.Config)
		view.MemoryMode = config.MemoryModeManual
		view.DefaultMemoryMB = mb
		if err := a.cmdSaveSettings(context.Background(), view); err == nil {
			t.Fatalf("非法手动内存 %d 应被拒绝", mb)
		}
	}
}

func TestSaveInstanceMemoryModesAndValidation(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	ctx := context.Background()
	if err := a.Commands.CreateInstance(ctx, "station", "1.20.4"); err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	save := func(mode string, mb int) error {
		return a.cmdSaveInstance(ctx, ui.InstanceSettingsView{Name: "station", VersionID: "1.20.4", Isolated: true, MemoryMode: mode, MemoryMB: mb})
	}
	if err := save(memory.InstanceFollow, 0); err != nil {
		t.Fatalf("跟随全局: %v", err)
	}
	if inst, _ := a.instances.Get(ctx, "station"); inst.MemoryMode != memory.InstanceFollow || inst.EffectiveMemoryMode() != memory.InstanceFollow {
		t.Fatalf("跟随全局保存异常: %+v", inst)
	}
	if err := save(memory.InstanceAuto, 0); err != nil {
		t.Fatalf("自动: %v", err)
	}
	if inst, _ := a.instances.Get(ctx, "station"); inst.MemoryMode != memory.InstanceAuto {
		t.Fatalf("自动保存异常: %+v", inst)
	}
	if err := save(memory.InstanceCustom, 4096); err != nil {
		t.Fatalf("自定义: %v", err)
	}
	if inst, _ := a.instances.Get(ctx, "station"); inst.MemoryMode != memory.InstanceCustom || inst.MemoryMB != 4096 {
		t.Fatalf("自定义保存异常: %+v", inst)
	}
	for _, mb := range []int{0, memory.MinMemoryMB - 1, memory.MaxMemoryMB + 1} {
		if err := save(memory.InstanceCustom, mb); err == nil {
			t.Fatalf("非法自定义内存 %d 应被拒绝", mb)
		}
	}
}
