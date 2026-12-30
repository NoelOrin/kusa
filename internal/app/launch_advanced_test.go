package app

import (
	"context"
	"testing"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/mc/instance"
	"github.com/NoelOrin/kusa/internal/ui"
)

func TestEffectiveLaunchAdvancedMergesGlobalAndInstance(t *testing.T) {
	a, _ := newTestApp(t)
	cfg := config.Default()
	cfg.Launch.MemoryInitialMB = 512
	cfg.Launch.ProcessPriority = "belowNormal"
	cfg.Launch.IPStack = "ipv4"
	cfg.Launch.PreLaunchCommand = "echo global"
	cfg.Launch.PreLaunchWait = true
	cfg.Launch.WindowTitle = "global {name}"
	cfg.Launch.CustomInfo = "global info"
	lock := true
	wait := false
	inst := instance.Instance{
		Name: "inst", VersionID: "1.20.4", MemoryInitialMB: 1024, LockMemory: &lock,
		ProcessPriority: "high", IPStack: "ipv6", PreLaunchCommand: "echo inst",
		PreLaunchWait: &wait, WindowTitle: "inst {user}", CustomInfo: "inst info",
	}
	adv := a.effectiveLaunchAdvanced(cfg, inst)
	if adv.MemoryInitialMB != 1024 || !adv.LockMemory || adv.ProcessPriority != "high" || adv.IPStack != "ipv6" {
		t.Fatalf("实例覆盖未生效: %+v", adv)
	}
	if adv.PreLaunchCommand != "echo inst" || adv.PreLaunchWait || adv.WindowTitle != "inst {user}" || adv.CustomInfo != "inst info" {
		t.Fatalf("实例覆盖未生效: %+v", adv)
	}
	// 零值实例应继承全局。
	adv = a.effectiveLaunchAdvanced(cfg, instance.Instance{Name: "i2", VersionID: "1.20.4"})
	if adv.MemoryInitialMB != 512 || adv.ProcessPriority != "belowNormal" || adv.IPStack != "ipv4" || !adv.PreLaunchWait || adv.WindowTitle != "global {name}" || adv.CustomInfo != "global info" {
		t.Fatalf("全局继承错误: %+v", adv)
	}
}

func TestRunPreLaunchCommand(t *testing.T) {
	a, _ := newTestApp(t)
	ctx := context.Background()
	if err := a.runPreLaunchCommand(ctx, "", true); err != nil {
		t.Fatalf("空命令应直接成功: %v", err)
	}
	if err := a.runPreLaunchCommand(ctx, "true", true); err != nil {
		t.Fatalf("等待命令成功: %v", err)
	}
	if err := a.runPreLaunchCommand(ctx, "exit 3", true); err == nil {
		t.Fatal("非零退出应报错")
	}
	if err := a.runPreLaunchCommand(ctx, "echo bg >/dev/null", false); err != nil {
		t.Fatalf("非等待命令应能启动: %v", err)
	}
}

func TestWindowTitleFor(t *testing.T) {
	got := windowTitleFor("{name} - {user} ({login})", "survival", "Steve", "microsoft")
	if got != "survival - Steve (microsoft)" {
		t.Fatalf("windowTitleFor = %q", got)
	}
	if windowTitleFor("", "a", "b", "c") != "" {
		t.Fatal("空模板应返回空串")
	}
}

func TestSaveInstanceAdvancedOverrides(t *testing.T) {
	a, _ := newTestApp(t)
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := a.cmdCreateInstance(ctx, "inst", "1.20.4"); err != nil {
		t.Fatalf("cmdCreateInstance: %v", err)
	}
	view := uiViewForInstance(a, "inst")
	view.MemoryInitialMB = 768
	view.LockMemory = "on"
	view.CustomInfo = "我的生存"
	view.PreLaunchCommand = "echo hi"
	view.PreLaunchWait = "on"
	view.ProcessPriority = "belowNormal"
	view.IPStack = "ipv4"
	view.WindowTitle = "mine"
	view.DisableCrashAnalysis = "off"
	if err := a.cmdSaveInstance(ctx, view); err != nil {
		t.Fatalf("cmdSaveInstance: %v", err)
	}
	inst, err := a.instances.Get(ctx, "inst")
	if err != nil {
		t.Fatal(err)
	}
	if inst.MemoryInitialMB != 768 || inst.LockMemory == nil || !*inst.LockMemory || inst.CustomInfo != "我的生存" {
		t.Fatalf("保存高级字段失败: %+v", inst)
	}
	if inst.PreLaunchCommand != "echo hi" || inst.PreLaunchWait == nil || !*inst.PreLaunchWait || inst.ProcessPriority != "belowNormal" || inst.IPStack != "ipv4" || inst.WindowTitle != "mine" {
		t.Fatalf("保存高级字段失败: %+v", inst)
	}
	if inst.DisableCrashAnalysis == nil || *inst.DisableCrashAnalysis {
		t.Fatalf("DisableCrashAnalysis 覆盖 = %v", inst.DisableCrashAnalysis)
	}
}

func uiViewForInstance(a *App, name string) ui.InstanceSettingsView {
	for _, v := range a.UI.Instances {
		if v.Name == name {
			return ui.InstanceSettingsView{
				Name: v.Name, VersionID: v.VersionID, Isolated: v.Isolated, MemoryMode: v.MemoryMode,
				MemoryMB: v.MemoryMB, JavaPath: v.JavaPath, GPUPreference: v.GPUPreference,
				ExtraJVM: v.ExtraJVM, ExtraGame: v.ExtraGame, WindowWidth: v.WindowWidth, WindowHeight: v.WindowHeight,
				Fullscreen: v.Fullscreen, AutoJoinServer: v.AutoJoinServer,
			}
		}
	}
	return ui.InstanceSettingsView{Name: name}
}
