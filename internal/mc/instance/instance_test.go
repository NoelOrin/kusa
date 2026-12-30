package instance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/NoelOrin/kusa/internal/mc/memory"
)

func TestValidateAcceptsReasonableName(t *testing.T) {
	valid := []string{"My Instance", "survival-1", "modpack.v2", "a", "生存", "创造模式"}
	for _, name := range valid {
		i := Instance{Name: name, VersionID: "1.20.4"}
		if err := i.Validate(); err != nil {
			t.Fatalf("%q 应合法，却报错: %v", name, err)
		}
	}
}

func TestValidateRejectsBadNames(t *testing.T) {
	invalid := []string{"", " padded", "a/b", "a:b", "a*b", "a?b", "a|b", "a<b"}
	for _, name := range invalid {
		i := Instance{Name: name, VersionID: "1.20.4"}
		if err := i.Validate(); err == nil {
			t.Fatalf("%q 应被拒绝", name)
		}
	}
}

func TestValidateRequiresVersion(t *testing.T) {
	i := Instance{Name: "ok", VersionID: "  "}
	if err := i.Validate(); err == nil {
		t.Fatal("空版本 id 应被拒绝")
	}
}

func TestValidateRejectsNegativeMemory(t *testing.T) {
	i := Instance{Name: "ok", VersionID: "1.20.4", MemoryMB: -1}
	if err := i.Validate(); err == nil {
		t.Fatal("负内存应被拒绝")
	}
}

func TestValidateMemorySolution(t *testing.T) {
	cases := []struct {
		name string
		mode string
		mb   int
		ok   bool
	}{
		{"新字段跟随全局", memory.InstanceFollow, 0, true},
		{"新字段自动", memory.InstanceAuto, 0, true},
		{"新字段自定义", memory.InstanceCustom, 4096, true},
		{"自定义下限", memory.InstanceCustom, memory.MinMemoryMB, true},
		{"自定义上限", memory.InstanceCustom, memory.MaxMemoryMB, true},
		{"自定义为0", memory.InstanceCustom, 0, false},
		{"自定义过低", memory.InstanceCustom, memory.MinMemoryMB - 1, false},
		{"自定义过高", memory.InstanceCustom, memory.MaxMemoryMB + 1, false},
		{"旧实例有值视为自定义", "", 4096, true},
		{"旧实例为0跟随全局", "", 0, true},
		{"旧实例过小视为非法自定义", "", memory.MinMemoryMB - 1, false},
		{"未知方案", "turbo", 2048, false},
		{"跟随全局保留隐藏值", memory.InstanceFollow, 4096, true},
		{"自动保留隐藏值", memory.InstanceAuto, 4096, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			i := Instance{Name: "ok", VersionID: "1.20.4", MemoryMode: tc.mode, MemoryMB: tc.mb}
			if err := i.Validate(); (err == nil) != tc.ok {
				t.Fatalf("Validate() err = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

func TestEffectiveMemoryModeLegacyCompatibility(t *testing.T) {
	cases := []struct {
		inst Instance
		want string
	}{
		{Instance{MemoryMB: 4096}, memory.InstanceCustom},
		{Instance{MemoryMB: 0}, memory.InstanceFollow},
		{Instance{MemoryMode: memory.InstanceFollow, MemoryMB: 4096}, memory.InstanceFollow},
		{Instance{MemoryMode: memory.InstanceAuto, MemoryMB: 4096}, memory.InstanceAuto},
		{Instance{MemoryMode: memory.InstanceCustom, MemoryMB: 4096}, memory.InstanceCustom},
		{Instance{MemoryMode: "unknown", MemoryMB: 4096}, memory.InstanceCustom},
	}
	for _, tc := range cases {
		if got := tc.inst.EffectiveMemoryMode(); got != tc.want {
			t.Fatalf("%+v EffectiveMemoryMode = %q, want %q", tc.inst, got, tc.want)
		}
	}
}

func TestLegacyInstanceJSONKeepsMemorySemantics(t *testing.T) {
	for _, tc := range []struct {
		body json.RawMessage
		want string
	}{
		{json.RawMessage(`{"Name":"old","VersionID":"1.20.4","Isolated":true,"MemoryMB":4096}`), memory.InstanceCustom},
		{json.RawMessage(`{"Name":"old","VersionID":"1.20.4","Isolated":true,"MemoryMB":0}`), memory.InstanceFollow},
	} {
		var got Instance
		if err := json.Unmarshal(tc.body, &got); err != nil {
			t.Fatal(err)
		}
		if got.EffectiveMemoryMode() != tc.want {
			t.Fatalf("%s EffectiveMemoryMode = %q, want %q", tc.body, got.EffectiveMemoryMode(), tc.want)
		}
	}
}

func TestMemoryModeJSONRoundTrip(t *testing.T) {
	orig := Instance{Name: "ok", VersionID: "1.20.4", MemoryMode: memory.InstanceAuto}
	data, err := json.Marshal(orig)
	if err != nil {
		t.Fatal(err)
	}
	var got Instance
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.MemoryMode != memory.InstanceAuto || got.EffectiveMemoryMode() != memory.InstanceAuto {
		t.Fatalf("往返 = %+v", got)
	}
}

func TestValidateWindowDimensions(t *testing.T) {
	for _, tc := range []struct {
		width, height int
		ok            bool
	}{
		{0, 0, true},
		{1280, 720, true},
		{-1, 720, false},
		{1280, -1, false},
		{1280, 0, false},
		{0, 720, false},
	} {
		i := Instance{Name: "ok", VersionID: "1.20.4", WindowWidth: tc.width, WindowHeight: tc.height}
		err := i.Validate()
		if (err == nil) != tc.ok {
			t.Fatalf("窗口 %dx%d: err = %v, want ok=%v", tc.width, tc.height, err, tc.ok)
		}
	}
}

func TestValidateAutoJoinServer(t *testing.T) {
	valid := []string{"", "mc.example.com", "mc.example.com:25565", "127.0.0.1:25566", "[::1]:25567"}
	for _, addr := range valid {
		i := Instance{Name: "ok", VersionID: "1.20.4", AutoJoinServer: addr}
		if err := i.Validate(); err != nil {
			t.Fatalf("合法地址 %q 被拒绝: %v", addr, err)
		}
	}
	invalid := []string{" ", "http://mc.example.com", "mc.example.com:", "mc.example.com:0", "mc.example.com:65536", "mc.example.com:abc", "bad host", "::1:25565"}
	for _, addr := range invalid {
		i := Instance{Name: "ok", VersionID: "1.20.4", AutoJoinServer: addr}
		if err := i.Validate(); err == nil {
			t.Fatalf("非法地址 %q 应被拒绝", addr)
		}
	}
}

func TestLayoutIsolatedUsesOwnDirs(t *testing.T) {
	root := "/instances/survival"
	l := LayoutFor(root, Instance{Name: "survival", Isolated: true})

	if l.GameDir != root {
		t.Fatalf("GameDir = %q, want %q", l.GameDir, root)
	}
	if l.ModsDir != filepath.Join(root, "mods") {
		t.Fatalf("ModsDir = %q", l.ModsDir)
	}
	if l.SavesDir != filepath.Join(root, "saves") {
		t.Fatalf("SavesDir = %q", l.SavesDir)
	}
}

func TestLayoutNonIsolatedSharesParent(t *testing.T) {
	root := "/instances/shared"
	l := LayoutFor(root, Instance{Name: "shared", Isolated: false})

	if l.ModsDir != filepath.Join("/instances", "mods") {
		t.Fatalf("非隔离实例应共享父级 mods，得到 %q", l.ModsDir)
	}
	if l.GameDir != "/instances" {
		t.Fatalf("GameDir = %q，应共享父级", l.GameDir)
	}
}

func TestEnsureLayoutCreatesDirs(t *testing.T) {
	root := filepath.Join(t.TempDir(), "inst")
	l := LayoutFor(root, Instance{Name: "inst", Isolated: true})

	if err := EnsureLayout(l); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{l.GameDir, l.ModsDir, l.SavesDir} {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			t.Fatalf("目录 %s 未创建: %v", dir, err)
		}
	}
}

func TestListReturnsSortedDirsOnly(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"beta", "alpha", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("实例数 = %d, want 2（应跳过文件与隐藏目录）: %+v", len(got), got)
	}
	if got[0].Name != "alpha" || got[1].Name != "beta" {
		t.Fatalf("未按名称排序: %+v", got)
	}
}

func TestListMissingRootIsEmpty(t *testing.T) {
	got, err := List(filepath.Join(t.TempDir(), "nope"))
	if err != nil {
		t.Fatalf("目录不存在不应报错: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("应为空，得到 %+v", got)
	}
}
