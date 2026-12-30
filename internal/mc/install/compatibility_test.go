package install

import (
	"errors"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/mc/loader"
)

func TestEvaluateVanillaNoConflict(t *testing.T) {
	c := Evaluate(Selection{MainLoader: loader.Vanilla, GameVersion: "1.20.4"})
	if c.Conflict != nil {
		t.Fatalf("原版不应冲突: %v", c.Conflict)
	}
	if len(c.Warnings) != 0 {
		t.Fatalf("原版不应有警告: %+v", c.Warnings)
	}
}

func TestEvaluateRejectsMultipleMainLoaders(t *testing.T) {
	pairs := [][]loader.Kind{
		{loader.Forge, loader.NeoForge},
		{loader.Forge, loader.Fabric},
		{loader.Fabric, loader.Kind("labymod")},
		{loader.Kind("legacyfabric"), loader.Kind("liteloader")},
	}
	for _, pair := range pairs {
		c := Evaluate(Selection{
			MainLoader:        pair[0],
			AdditionalLoaders: []loader.Kind{pair[1]},
			GameVersion:       "1.20.4",
		})
		if !errors.Is(c.Conflict, ErrIncompatible) {
			t.Fatalf("%s + %s 应拒绝: %+v", pair[0], pair[1], c)
		}
	}
}

func TestEvaluateOptiFineForgeRequirement(t *testing.T) {
	// 精确版本匹配：forderungen 含点号需完全一致。
	ok := Evaluate(Selection{
		MainLoader:               loader.Forge,
		LoaderVersion:            "47.2.0",
		OptiFine:                 "HD_U_H9",
		OptiFineForgeRequirement: "47.2.0",
		GameVersion:              "1.20.1",
	})
	if ok.Conflict != nil {
		t.Fatalf("匹配的 OptiFine+Forge 应通过: %v", ok.Conflict)
	}

	bad := Evaluate(Selection{
		MainLoader:               loader.Forge,
		LoaderVersion:            "47.3.0",
		OptiFine:                 "HD_U_H9",
		OptiFineForgeRequirement: "47.2.0",
		GameVersion:              "1.20.1",
	})
	if !errors.Is(bad.Conflict, ErrIncompatible) {
		t.Fatalf("Forge 版本不匹配应拒绝: %+v", bad)
	}

	// 修订号形式（无点号）与 Forge 的 revision 比较。
	rev := Evaluate(Selection{
		MainLoader:               loader.Forge,
		LoaderVersion:            "1.20.1-47.2.0",
		OptiFine:                 "HD_U_H9",
		OptiFineForgeRequirement: "48",
		GameVersion:              "1.20.1",
	})
	if !errors.Is(rev.Conflict, ErrIncompatible) {
		t.Fatalf("Forge revision 47 与要求 48 不匹配: %+v", rev)
	}
}

func TestEvaluateOptiFineNeoForgeRequirement(t *testing.T) {
	ok := Evaluate(Selection{
		MainLoader:                  loader.NeoForge,
		LoaderVersion:               "20.4.237",
		OptiFine:                    "HD_U_H9",
		OptiFineNeoForgeRequirement: "20.4.237",
		GameVersion:                 "1.20.4",
	})
	if ok.Conflict != nil {
		t.Fatalf("匹配的 OptiFine+NeoForge 应通过: %v", ok.Conflict)
	}

	bad := Evaluate(Selection{
		MainLoader:                  loader.NeoForge,
		LoaderVersion:               "20.4.238",
		OptiFine:                    "HD_U_H9",
		OptiFineNeoForgeRequirement: "20.4.237",
		GameVersion:                 "1.20.4",
	})
	if !errors.Is(bad.Conflict, ErrIncompatible) {
		t.Fatalf("NeoForge 版本不匹配应拒绝: %+v", bad)
	}

	missing := Evaluate(Selection{
		MainLoader:    loader.NeoForge,
		LoaderVersion: "20.4.237",
		OptiFine:      "HD_U_H9",
		GameVersion:   "1.20.4",
	})
	if !errors.Is(missing.Conflict, ErrIncompatible) {
		t.Fatalf("OptiFine 无 NeoForge 要求时应拒绝: %+v", missing)
	}
}

func TestEvaluateOptiFineCrossRequirementAndFabric(t *testing.T) {
	// OptiFine 只声明 Forge 要求时不可与 NeoForge 共存。
	c := Evaluate(Selection{
		MainLoader:               loader.NeoForge,
		LoaderVersion:            "20.4.237",
		OptiFine:                 "HD_U_H9",
		OptiFineForgeRequirement: "47.2.0",
		GameVersion:              "1.20.4",
	})
	if !errors.Is(c.Conflict, ErrIncompatible) {
		t.Fatalf("OptiFine 带 Forge 要求与 NeoForge 互斥: %+v", c)
	}

	// 1.20.5+ 的 OptiFine + Fabric 物理互斥。
	tooNew := Evaluate(Selection{
		MainLoader:  loader.Fabric,
		OptiFine:    "HD_U_H9",
		OptiFabric:  "1.0.0",
		GameVersion: "1.20.5",
	})
	if !errors.Is(tooNew.Conflict, ErrIncompatible) {
		t.Fatalf("1.20.5 的 OptiFine+Fabric 应拒绝: %+v", tooNew)
	}
}

func TestEvaluateWarnings(t *testing.T) {
	fabric := Evaluate(Selection{
		MainLoader:  loader.Fabric,
		GameVersion: "1.20.4",
	})
	if !hasWarning(fabric.Warnings, "install.warning.fabric_api") {
		t.Fatalf("Fabric 缺 FabricAPI 应告警: %+v", fabric.Warnings)
	}

	optiFabric := Evaluate(Selection{
		MainLoader:  loader.Fabric,
		OptiFine:    "HD_U_H9",
		GameVersion: "1.20.4",
	})
	if !hasWarning(optiFabric.Warnings, "install.warning.optifabric") {
		t.Fatalf("Fabric+OptiFine 无 OptiFabric 应告警: %+v", optiFabric.Warnings)
	}
	if !hasWarning(optiFabric.Warnings, "install.warning.mod_optifine") {
		t.Fatalf("1.16+ Fabric+OptiFine 应告警 mod_optifine: %+v", optiFabric.Warnings)
	}

	old := Evaluate(Selection{
		MainLoader:  loader.Fabric,
		OptiFine:    "HD_U_H9",
		GameVersion: "1.14.4",
	})
	if !hasWarning(old.Warnings, "install.warning.optifabric_old") {
		t.Fatalf("1.14-1.15 应告警 optifabric_old: %+v", old.Warnings)
	}

	withOptiFabric := Evaluate(Selection{
		MainLoader:  loader.Fabric,
		OptiFine:    "HD_U_H9",
		OptiFabric:  "1.0.0",
		FabricAPI:   "0.100.0",
		GameVersion: "1.20.4",
	})
	if hasWarning(withOptiFabric.Warnings, "install.warning.fabric_api") ||
		hasWarning(withOptiFabric.Warnings, "install.warning.optifabric") {
		t.Fatalf("组件齐全不该有对应警告: %+v", withOptiFabric.Warnings)
	}
}

func TestEvaluateOptiFabricRequiresFabricAndOptiFine(t *testing.T) {
	c := Evaluate(Selection{
		MainLoader:  loader.Fabric,
		OptiFabric:  "1.0.0",
		GameVersion: "1.20.4",
	})
	if !errors.Is(c.Conflict, ErrIncompatible) {
		t.Fatalf("无 OptiFine 时 OptiFabric 应冲突: %+v", c)
	}
}

func TestEvaluateRejectsLiteLoaderWithNeoForge(t *testing.T) {
	c := Evaluate(Selection{
		MainLoader:        loader.Kind("liteloader"),
		AdditionalLoaders: []loader.Kind{loader.NeoForge},
		GameVersion:       "1.12.2",
	})
	if !errors.Is(c.Conflict, ErrIncompatible) {
		t.Fatalf("LiteLoader 与 NeoForge 互斥: %+v", c)
	}
	if !strings.Contains(c.Conflict.Error(), "LiteLoader") {
		t.Fatalf("冲突信息应指明组件: %v", c.Conflict)
	}
}

func hasWarning(ws []Warning, code string) bool {
	for _, w := range ws {
		if w.Code == code {
			return true
		}
	}
	return false
}
