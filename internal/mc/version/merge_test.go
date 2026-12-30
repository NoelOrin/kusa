package version

import (
	"errors"
	"testing"
)

func TestMergeChildOverridesScalars(t *testing.T) {
	parent := Manifest{ID: "1.20.4", MainClass: "net.minecraft.client.main.Main", Assets: "legacy"}
	child := Manifest{ID: "fabric-loader-0.15", InheritsFrom: "1.20.4", MainClass: "net.fabricmc.loader.impl.launch.knot.KnotClient"}

	got := Merge(parent, child)

	if got.ID != "fabric-loader-0.15" {
		t.Fatalf("ID = %q", got.ID)
	}
	if got.MainClass != "net.fabricmc.loader.impl.launch.knot.KnotClient" {
		t.Fatalf("MainClass = %q, 应被 child 覆盖", got.MainClass)
	}
	if got.Assets != "legacy" {
		t.Fatalf("Assets = %q, 应继承 parent", got.Assets)
	}
	if got.InheritsFrom != "" {
		t.Fatalf("合并后不应保留 inheritsFrom，实际 %q", got.InheritsFrom)
	}
}

func TestMergeChildEmptyScalarKeepsParent(t *testing.T) {
	parent := Manifest{ID: "1.20.4", MainClass: "Main", Assets: "5"}
	child := Manifest{ID: "fabric", InheritsFrom: "1.20.4"}

	got := Merge(parent, child)

	if got.MainClass != "Main" || got.Assets != "5" {
		t.Fatalf("空字段不应覆盖父值，得到 %+v", got)
	}
}

func TestMergeLibrariesChildFirst(t *testing.T) {
	parent := Manifest{Libraries: []Library{{Name: "com.mojang:client:1.20.4"}}}
	child := Manifest{Libraries: []Library{{Name: "net.fabricmc:fabric-loader:0.15"}}}

	got := Merge(parent, child)

	if len(got.Libraries) != 2 {
		t.Fatalf("库数量 = %d, want 2", len(got.Libraries))
	}
	if got.Libraries[0].Name != "net.fabricmc:fabric-loader:0.15" {
		t.Fatalf("child 库应排在前，得到 %q", got.Libraries[0].Name)
	}
}

func TestMergeArgumentsChildFirst(t *testing.T) {
	parent := &Arguments{Game: []Argument{{Value: "--port"}}, JVM: []Argument{{Value: "-Xmx2G"}}}
	child := &Arguments{Game: []Argument{{Value: "--tweakClass"}}, JVM: []Argument{{Value: "-DFabric"}}}

	got := Merge(Manifest{Arguments: parent}, Manifest{Arguments: child})

	if len(got.Arguments.Game) != 2 || got.Arguments.Game[0].Value != "--tweakClass" {
		t.Fatalf("game 参数应 child 在前，得到 %+v", got.Arguments.Game)
	}
	if len(got.Arguments.JVM) != 2 || got.Arguments.JVM[0].Value != "-DFabric" {
		t.Fatalf("jvm 参数应 child 在前，得到 %+v", got.Arguments.JVM)
	}
}

func TestMergeNewArgumentsDropsLegacy(t *testing.T) {
	parent := Manifest{LegacyArguments: "--username ${auth_player_name}"}
	child := Manifest{Arguments: &Arguments{Game: []Argument{{Value: "--username"}}}}

	got := Merge(parent, child)

	if got.LegacyArguments != "" {
		t.Fatalf("用了新格式就不应保留 minecraftArguments，实际 %q", got.LegacyArguments)
	}
}

func TestMergeArgumentsAgainstNilParent(t *testing.T) {
	child := &Arguments{Game: []Argument{{Value: "--a"}}}
	got := Merge(Manifest{}, Manifest{Arguments: child})

	if got.Arguments == nil || len(got.Arguments.Game) != 1 {
		t.Fatalf("父无参数时应直接用 child，得到 %+v", got.Arguments)
	}
}

func TestResolveWalksInheritanceChain(t *testing.T) {
	manifests := map[string]Manifest{
		"1.20.4": {ID: "1.20.4", MainClass: "Vanilla", Libraries: []Library{{Name: "vanilla-lib"}}},
		"fabric": {ID: "fabric", InheritsFrom: "1.20.4", MainClass: "Knot", Libraries: []Library{{Name: "fabric-lib"}}},
	}

	got, err := Resolve(manifests["fabric"], func(id string) (Manifest, error) {
		m, ok := manifests[id]
		if !ok {
			return Manifest{}, errors.New("not found")
		}
		return m, nil
	})
	if err != nil {
		t.Fatalf("Resolve() 出错: %v", err)
	}
	if got.MainClass != "Knot" {
		t.Fatalf("MainClass = %q", got.MainClass)
	}
	if len(got.Libraries) != 2 || got.Libraries[0].Name != "fabric-lib" {
		t.Fatalf("库合并错误: %+v", got.Libraries)
	}
}

func TestResolveReportsMissingAncestor(t *testing.T) {
	head := Manifest{ID: "fabric", InheritsFrom: "1.20.4"}

	_, err := Resolve(head, func(string) (Manifest, error) { return Manifest{}, errors.New("not found") })
	if err == nil {
		t.Fatal("缺父版本应报错")
	}
}

func TestResolveDetectsCycle(t *testing.T) {
	a := Manifest{ID: "a", InheritsFrom: "b"}
	b := Manifest{ID: "b", InheritsFrom: "a"}

	_, err := Resolve(a, func(id string) (Manifest, error) {
		if id == "b" {
			return b, nil
		}
		return a, nil
	})
	if err == nil {
		t.Fatal("继承链成环应报错")
	}
}

func TestResolveSetsGameVersionFromRoot(t *testing.T) {
	manifests := map[string]Manifest{
		"1.20.4": {ID: "1.20.4", MainClass: "Vanilla"},
		"fabric": {ID: "fabric-loader-0.16.0-1.20.4", InheritsFrom: "1.20.4", MainClass: "Knot"},
	}
	got, err := Resolve(manifests["fabric"], func(id string) (Manifest, error) {
		return manifests[id], nil
	})
	if err != nil {
		t.Fatalf("Resolve() 出错: %v", err)
	}
	if got.GameVersion != "1.20.4" {
		t.Fatalf("GameVersion = %q, want 1.20.4", got.GameVersion)
	}
}

func TestMergePreservesParentGameVersion(t *testing.T) {
	parent := Manifest{ID: "1.20.4", GameVersion: "1.20.4"}
	got := Merge(parent, Manifest{ID: "fabric-loader-0.16.0-1.20.4"})
	if got.GameVersion != "1.20.4" {
		t.Fatalf("GameVersion = %q, child 未提供时应继承父值", got.GameVersion)
	}
	child := Manifest{ID: "custom", GameVersion: "1.21.1"}
	if got := Merge(parent, child); got.GameVersion != "1.21.1" {
		t.Fatalf("GameVersion = %q, child 提供时应覆盖", got.GameVersion)
	}
}
