package app

import (
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/mc/loader"
	"github.com/NoelOrin/kusa/internal/ui"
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

func TestModrinthLoaderDetection(t *testing.T) {
	cases := map[string]string{
		"1.20.4":                       "",
		"fabric-loader-0.15.11-1.20.4": "fabric",
		"1.20.4-forge-47.2.0":          "forge",
		"neoforge-20.4.237":            "neoforge",
		"quilt-loader-0.20.0-1.20.4":   "quilt",
	}
	for versionID, want := range cases {
		if got := modrinthLoader(versionID); got != want {
			t.Errorf("modrinthLoader(%q) = %q, want %q", versionID, got, want)
		}
	}
}

func TestCheckInstallWarningsAndConflict(t *testing.T) {
	a := &App{}
	fabric := a.cmdCheckInstall(ui.InstallRequest{VersionID: "1.20.4", LoaderID: "fabric", LoaderVersion: "0.15.11"})
	if fabric.Conflict != "" || len(fabric.Warnings) == 0 || fabric.Warnings[0] != "install.warning.fabric_api" {
		t.Fatalf("fabric without addons = %+v", fabric)
	}
	withAddon := a.cmdCheckInstall(ui.InstallRequest{
		VersionID: "1.20.4", LoaderID: "fabric", LoaderVersion: "0.15.11",
		Addons: []ui.InstallAddonChoice{{Kind: "fabric-api"}},
	})
	if withAddon.Conflict != "" || len(withAddon.Warnings) != 0 {
		t.Fatalf("fabric with auto addon = %+v", withAddon)
	}
	disabled := a.cmdCheckInstall(ui.InstallRequest{
		VersionID: "1.20.4", LoaderID: "fabric", LoaderVersion: "0.15.11",
		Addons: []ui.InstallAddonChoice{{Kind: "fabric-api", Disabled: true}},
	})
	if len(disabled.Warnings) == 0 {
		t.Fatalf("disabled addon should warn: %+v", disabled)
	}
	conflict := a.cmdCheckInstall(ui.InstallRequest{VersionID: "1.20.5", LoaderID: "fabric", OptiFineVersion: "1.20.5"})
	if conflict.Conflict == "" {
		t.Fatalf("fabric+optifine on 1.20.5 should conflict: %+v", conflict)
	}
	compatible := a.cmdCheckInstall(ui.InstallRequest{VersionID: "1.20.4", LoaderID: "fabric", LoaderVersion: "0.15.11", OptiFineVersion: "HD_U_I6"})
	if compatible.Conflict != "" || len(compatible.Warnings) == 0 {
		t.Fatalf("fabric+optifine should warn about missing OptiFabric: %+v", compatible)
	}
}

func TestInstallRequestRejectsOptiFabricWithoutOptiFine(t *testing.T) {
	a := &App{}
	check := a.cmdCheckInstall(ui.InstallRequest{
		VersionID: "1.20.4", LoaderID: "fabric", LoaderVersion: "0.15.11",
		Addons: []ui.InstallAddonChoice{{Kind: "optifabric"}},
	})
	if check.Conflict == "" || !strings.Contains(check.Conflict, "OptiFabric") {
		t.Fatalf("optifabric without optifine = %+v", check)
	}
}
