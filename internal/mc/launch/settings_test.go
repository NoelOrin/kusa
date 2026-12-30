package launch

import (
	"reflect"
	"testing"
)

func TestMergeInheritsGlobalDefaultsForZeroOverrides(t *testing.T) {
	defaults := Defaults{
		ExtraJVM: []string{"-XX:+UseG1GC"}, ExtraGame: []string{"--demo"},
		WindowWidth: 854, WindowHeight: 480, Fullscreen: true, AutoJoinServer: "global.example.com:25565",
	}
	got := Merge(defaults, Overrides{})
	if !reflect.DeepEqual(got, defaults) {
		t.Fatalf("Merge 零覆盖应等于全局默认: %+v", got)
	}
	got.ExtraJVM[0] = "-Xmx1G"
	got.ExtraGame[0] = "--changed"
	if defaults.ExtraJVM[0] != "-XX:+UseG1GC" || defaults.ExtraGame[0] != "--demo" {
		t.Fatalf("Merge 结果不应与全局默认共享切片: %+v", defaults)
	}
}

func TestMergeUsesNonZeroInstanceOverrides(t *testing.T) {
	defaults := Defaults{
		ExtraJVM: []string{"-XX:+UseG1GC"}, ExtraGame: []string{"--demo"},
		WindowWidth: 854, WindowHeight: 480, Fullscreen: false, AutoJoinServer: "global.example.com:25565",
	}
	fullscreen := true
	got := Merge(defaults, Overrides{
		ExtraJVM: []string{"-Dfoo=bar"}, ExtraGame: []string{"--fullscreen"},
		WindowWidth: 1280, WindowHeight: 720, Fullscreen: &fullscreen, AutoJoinServer: "instance.example.com:25566",
	})
	want := Defaults{
		ExtraJVM: []string{"-Dfoo=bar"}, ExtraGame: []string{"--fullscreen"},
		WindowWidth: 1280, WindowHeight: 720, Fullscreen: true, AutoJoinServer: "instance.example.com:25566",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("实例非零值应覆盖全局: %+v, want %+v", got, want)
	}
}

func TestMergeAutoJoinServerInheritsAndOverrides(t *testing.T) {
	defaults := Defaults{AutoJoinServer: "global.example.com:25565"}
	if got := Merge(defaults, Overrides{}); got.AutoJoinServer != defaults.AutoJoinServer {
		t.Fatalf("空实例地址应继承全局: %+v", got)
	}
	if got := Merge(defaults, Overrides{AutoJoinServer: "instance.example.com:25566"}); got.AutoJoinServer != "instance.example.com:25566" {
		t.Fatalf("实例地址应覆盖全局: %+v", got)
	}
}

func TestMergeExplicitFalseFullscreenOverridesGlobalTrue(t *testing.T) {
	defaults := Defaults{WindowWidth: 854, WindowHeight: 480, Fullscreen: true}
	fullscreen := false
	got := Merge(defaults, Overrides{Fullscreen: &fullscreen})
	if got.Fullscreen {
		t.Fatal("实例显式关闭全屏应覆盖全局全屏")
	}
}
