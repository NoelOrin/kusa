package install

import (
	"testing"

	"github.com/NoelOrin/kusa/internal/mc/loader"
)

func TestCombinedVersionIDOrder(t *testing.T) {
	got := combinedVersionID("1.12.2", []resolvedLoader{
		{kind: loader.OptiFine, profile: loader.Profile{LoaderVersion: "1.12.2-OptiFine_HD_U_G5"}},
		{kind: loader.Forge, profile: loader.Profile{LoaderVersion: "14.23.5"}},
		{kind: loader.LiteLoader, profile: loader.Profile{LoaderVersion: "1.12.2"}},
		{kind: loader.Fabric, profile: loader.Profile{LoaderVersion: "0.15.11+local"}},
	})
	want := "1.12.2-Fabric_0.15.11-Forge_14.23.5-LiteLoader-OptiFine_HD_U_G5"
	if got != want {
		t.Fatalf("combinedVersionID = %q, want %q", got, want)
	}
}
