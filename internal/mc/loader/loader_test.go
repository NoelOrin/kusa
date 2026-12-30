package loader

import "testing"

func TestSpecValidate(t *testing.T) {
	cases := []struct {
		name string
		spec Spec
		ok   bool
	}{
		{"fabric ok", Spec{Kind: Fabric, GameVersion: "1.20.4"}, true},
		{"vanilla ok", Spec{Kind: Vanilla}, true},
		{"fabric 缺游戏版本", Spec{Kind: Fabric}, false},
		{"未知类型", Spec{Kind: "weird", GameVersion: "1.20.4"}, false},
	}
	for _, c := range cases {
		err := c.spec.Validate()
		if c.ok && err != nil {
			t.Fatalf("%s: 应合法，却报 %v", c.name, err)
		}
		if !c.ok && err == nil {
			t.Fatalf("%s: 应报错", c.name)
		}
	}
}

func TestVersionID(t *testing.T) {
	cases := map[string]string{
		Spec{Kind: Fabric, GameVersion: "1.20.4", LoaderVersion: "0.15.0"}.VersionID(): "fabric-loader-0.15.0-1.20.4",
		Spec{Kind: Forge, GameVersion: "1.20.4", LoaderVersion: "49.0.30"}.VersionID(): "1.20.4-forge-49.0.30",
		Spec{Kind: NeoForge, LoaderVersion: "20.4.100"}.VersionID():                    "neoforge-20.4.100",
		Spec{Kind: Vanilla, GameVersion: "1.20.4"}.VersionID():                         "1.20.4",
	}
	for got, want := range cases {
		if got != want {
			t.Fatalf("VersionID = %q, want %q", got, want)
		}
	}
}

func TestMetadataURLForFabric(t *testing.T) {
	url, err := Spec{Kind: Fabric, GameVersion: "1.20.4", LoaderVersion: "0.15.0"}.MetadataURL()
	if err != nil {
		t.Fatal(err)
	}
	want := "https://meta.fabricmc.net/v2/versions/loader/1.20.4/0.15.0/profile/json"
	if url != want {
		t.Fatalf("url = %q, want %q", url, want)
	}
}

func TestMetadataURLFabricLatest(t *testing.T) {
	url, err := Spec{Kind: Fabric, GameVersion: "1.20.4"}.MetadataURL()
	if err != nil {
		t.Fatal(err)
	}
	if url != "https://meta.fabricmc.net/v2/versions/loader/1.20.4/latest/profile/json" {
		t.Fatalf("url = %q", url)
	}
}

func TestMetadataURLForForgeIsEmpty(t *testing.T) {
	url, err := Spec{Kind: Forge, GameVersion: "1.20.4", LoaderVersion: "49.0.30"}.MetadataURL()
	if err != nil {
		t.Fatal(err)
	}
	if url != "" {
		t.Fatalf("Forge 没有直接清单端点，应返回空，得到 %q", url)
	}
}

func TestDetect(t *testing.T) {
	cases := map[string]Kind{
		"fabric-loader-0.15.0-1.20.4": Fabric,
		"quilt-loader-0.23-1.20.4":    Quilt,
		"neoforge-20.4.100":           NeoForge,
		"1.20.4-forge-49.0.30":        Forge,
		"1.20.4":                      Vanilla,
		"1.7.10":                      Vanilla,
	}
	for id, want := range cases {
		if got := Detect(id); got != want {
			t.Fatalf("Detect(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestSpecValidateSevenKinds(t *testing.T) {
	kinds := []Kind{Fabric, Forge, NeoForge, OptiFine, LiteLoader, LabyMod, LegacyFabric, Quilt}
	for _, kind := range kinds {
		if err := (Spec{Kind: kind, GameVersion: "1.20.4"}).Validate(); err != nil {
			t.Fatalf("%s 应合法: %v", kind, err)
		}
		if err := (Spec{Kind: kind}).Validate(); err == nil {
			t.Fatalf("%s 缺游戏版本应报错", kind)
		}
	}
}

func TestVersionIDSevenKinds(t *testing.T) {
	cases := map[string]string{
		Spec{Kind: Fabric, GameVersion: "1.20.4", LoaderVersion: "0.16.0"}.VersionID():              "fabric-loader-0.16.0-1.20.4",
		Spec{Kind: LegacyFabric, GameVersion: "1.12.2", LoaderVersion: "0.16.0"}.VersionID():        "legacy-fabric-loader-0.16.0-1.12.2",
		Spec{Kind: Forge, GameVersion: "1.20.4", LoaderVersion: "49.0.30"}.VersionID():              "1.20.4-forge-49.0.30",
		Spec{Kind: NeoForge, LoaderVersion: "20.4.100"}.VersionID():                                 "neoforge-20.4.100",
		Spec{Kind: OptiFine, GameVersion: "1.20.4", LoaderVersion: "HD_U_I6"}.VersionID():           "1.20.4-OptiFine_HD_U_I6",
		Spec{Kind: OptiFine, GameVersion: "1.20.4", LoaderVersion: "OptiFine_HD_U_I6"}.VersionID():  "1.20.4-OptiFine_HD_U_I6",
		Spec{Kind: LiteLoader, GameVersion: "1.12.2", LoaderVersion: "1.12.2-SNAPSHOT"}.VersionID(): "1.12.2-LiteLoader",
		Spec{Kind: LabyMod, GameVersion: "1.20.4", LoaderVersion: "ff02b0f3"}.VersionID():           "labymod-ff02b0f3-1.20.4",
		Spec{Kind: Quilt, GameVersion: "1.20.4", LoaderVersion: "0.23"}.VersionID():                 "quilt-loader-0.23-1.20.4",
	}
	for got, want := range cases {
		if got != want {
			t.Fatalf("VersionID = %q, want %q", got, want)
		}
	}
}

func TestDetectSevenKinds(t *testing.T) {
	cases := map[string]Kind{
		"legacy-fabric-loader-0.16.0-1.12.2": LegacyFabric,
		"fabric-loader-0.16.0-1.20.4":        Fabric,
		"quilt-loader-0.23-1.20.4":           Quilt,
		"1.20.4-forge-49.0.30":               Forge,
		"neoforge-20.4.100":                  NeoForge,
		"1.20.1-neoforge-47.1.99":            NeoForge,
		"1.20.4-OptiFine_HD_U_I6":            OptiFine,
		"1.12.2-LiteLoader":                  LiteLoader,
		"labymod-ff02b0f3-1.20.4":            LabyMod,
		"1.20.4":                             Vanilla,
	}
	for id, want := range cases {
		if got := Detect(id); got != want {
			t.Fatalf("Detect(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestMetadataURLForLegacyFabric(t *testing.T) {
	url, err := Spec{Kind: LegacyFabric, GameVersion: "1.12.2", LoaderVersion: "0.16.0"}.MetadataURL()
	if err != nil {
		t.Fatal(err)
	}
	want := "https://meta.legacyfabric.net/v2/versions/loader/1.12.2/0.16.0/profile/json"
	if url != want {
		t.Fatalf("url = %q, want %q", url, want)
	}
}
