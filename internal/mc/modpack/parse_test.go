package modpack

import (
	"errors"
	"reflect"
	"testing"
)

func TestInspectArchive(t *testing.T) {
	path := makeZip(t, map[string]string{
		".minecraft/versions/1.20.1-forge-47.2.0/1.20.1-forge-47.2.0.json": `{"id":"1.20.1-forge-47.2.0","inheritsFrom":"1.20.1"}`,
		".minecraft/mods/a.jar":   "a",
		".minecraft/config/x.txt": "x",
	})
	m, err := Inspect(path)
	if err != nil {
		t.Fatalf("Inspect error: %v", err)
	}
	if m.Format != FormatArchive || m.MCVersion != "1.20.1" || m.LoaderID != "forge" || m.LoaderVersion != "47.2.0" {
		t.Fatalf("manifest = %+v", m)
	}
	if m.Name != "1.20.1-forge-47.2.0" {
		t.Fatalf("name = %q", m.Name)
	}
	ov := overrideDests(m)
	if ov["mods/a.jar"] != ".minecraft/mods/a.jar" || ov["config/x.txt"] != ".minecraft/config/x.txt" {
		t.Fatalf("overrides = %v", ov)
	}
}

func TestInspectHMCL(t *testing.T) {
	path := makeZip(t, map[string]string{
		"modpack.json":           `{"name":"HMCL Pack","gameVersion":"1.20.1","author":"Ann","version":"2.0","description":"desc"}`,
		"minecraft/mods/a.jar":   "a",
		"minecraft/config/x.txt": "x",
	})
	m, err := Inspect(path)
	if err != nil {
		t.Fatalf("Inspect error: %v", err)
	}
	if m.Format != FormatHMCL || m.Name != "HMCL Pack" || m.Version != "2.0" || m.Author != "Ann" || m.Description != "desc" || m.MCVersion != "1.20.1" {
		t.Fatalf("manifest = %+v", m)
	}
	ov := overrideDests(m)
	if ov["mods/a.jar"] != "minecraft/mods/a.jar" || ov["config/x.txt"] != "minecraft/config/x.txt" {
		t.Fatalf("overrides = %v", ov)
	}
}

func TestInspectHMCLErrors(t *testing.T) {
	path := makeZip(t, map[string]string{"modpack.json": `{"name":"No Version"}`})
	if _, err := Inspect(path); !errors.Is(err, ErrInvalidPack) {
		t.Fatalf("missing gameVersion err = %v, want ErrInvalidPack", err)
	}
	path = makeZip(t, map[string]string{"modpack.json": "not json"})
	if _, err := Inspect(path); !errors.Is(err, ErrInvalidPack) {
		t.Fatalf("bad json err = %v, want ErrInvalidPack", err)
	}
}

func TestInspectMultiMC(t *testing.T) {
	path := makeZip(t, map[string]string{
		"mmc-pack.json": `{"components":[
			{"uid":"org.lwjgl","version":"3.3.1"},
			{"uid":"net.minecraft","version":"1.20.1"},
			{"uid":"net.fabricmc.fabric-loader","version":"0.15.0"}
		]}`,
		"instance.cfg":           "name=My MMC\r\niconKey=icon\r\n",
		".minecraft/options.txt": "pauseOnLostFocus:false",
		"libraries/foo/bar.jar":  "lib",
	})
	m, err := Inspect(path)
	if err != nil {
		t.Fatalf("Inspect error: %v", err)
	}
	if m.Format != FormatMultiMC || m.Name != "My MMC" || m.MCVersion != "1.20.1" || m.LoaderID != "fabric" || m.LoaderVersion != "0.15.0" {
		t.Fatalf("manifest = %+v", m)
	}
	ov := overrideDests(m)
	if ov["options.txt"] != ".minecraft/options.txt" || ov["libraries/foo/bar.jar"] != "libraries/foo/bar.jar" {
		t.Fatalf("overrides = %v", ov)
	}
}

func TestInspectMultiMCLoaders(t *testing.T) {
	cases := []struct {
		uid, version, loader, loaderVersion string
		wantErr                             bool
	}{
		{"net.minecraftforge", "47.2.0", "forge", "47.2.0", false},
		{"net.minecraftforge", "0.2.10", "cleanroom", "0.2.10", false},
		{"net.neoforged", "20.4.1", "neoforge", "20.4.1", false},
		{"org.quiltmc.quilt-loader", "0.20.0", "", "", true},
	}
	for _, tc := range cases {
		path := makeZip(t, map[string]string{
			"mmc-pack.json": `{"components":[{"uid":"net.minecraft","version":"1.20.1"},{"uid":"` + tc.uid + `","version":"` + tc.version + `"}]}`,
			"instance.cfg":  "name=X",
		})
		m, err := Inspect(path)
		if tc.wantErr {
			if !errors.Is(err, ErrInvalidPack) {
				t.Fatalf("%s err = %v, want ErrInvalidPack", tc.uid, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s error: %v", tc.uid, err)
		}
		if m.LoaderID != tc.loader || m.LoaderVersion != tc.loaderVersion {
			t.Fatalf("%s loader = %s/%s, want %s/%s", tc.uid, m.LoaderID, m.LoaderVersion, tc.loader, tc.loaderVersion)
		}
	}
}

func TestInspectCurseForge(t *testing.T) {
	path := makeZip(t, map[string]string{
		"manifest.json": `{
			"minecraft":{"version":"1.20.1","modLoaders":[{"id":"forge-47.2.0","primary":true}]},
			"manifestType":"minecraftModpack","manifestVersion":1,
			"name":"CF Pack","version":"1.1","author":"Bob",
			"files":[
				{"projectID":123,"fileID":456,"required":true},
				{"projectID":789,"fileID":101,"required":false}
			],
			"overrides":"overrides"
		}`,
		"overrides/config/a.toml": "x",
	})
	m, err := Inspect(path)
	if err != nil {
		t.Fatalf("Inspect error: %v", err)
	}
	if m.Format != FormatCurseForge || m.Name != "CF Pack" || m.Version != "1.1" || m.Author != "Bob" || m.MCVersion != "1.20.1" || m.LoaderID != "forge" || m.LoaderVersion != "47.2.0" {
		t.Fatalf("manifest = %+v", m)
	}
	if len(m.Files) != 2 {
		t.Fatalf("files = %+v", m.Files)
	}
	if m.Files[0].Path != "mods/123-456.jar" || m.Files[0].ProjectID != "123" || m.Files[0].FileID != "456" {
		t.Fatalf("file[0] = %+v", m.Files[0])
	}
	if ov := overrideDests(m); ov["config/a.toml"] != "overrides/config/a.toml" {
		t.Fatalf("overrides = %v", ov)
	}
}

func TestInspectCurseForgeErrors(t *testing.T) {
	cases := []string{
		`{"name":"x","files":[]}`,
		`{"minecraft":{"version":"1.20.1","modLoaders":[{"id":"quilt-1.0"}]},"files":[]}`,
		`{"minecraft":{"version":"1.20.1","modLoaders":[{"id":"forge-recommended"}]},"files":[]}`,
		`{"minecraft":{"version":"1.20.1","modLoaders":[]},"files":[{"projectID":1}]}`,
	}
	for _, manifest := range cases {
		path := makeZip(t, map[string]string{"manifest.json": manifest})
		if _, err := Inspect(path); !errors.Is(err, ErrInvalidPack) {
			t.Fatalf("Inspect(%s) err = %v, want ErrInvalidPack", manifest, err)
		}
	}
}

func TestInspectModrinth(t *testing.T) {
	sha := "0123456789abcdef0123456789abcdef01234567"
	path := makeZip(t, map[string]string{
		"modrinth.index.json": `{
			"formatVersion":1,
			"game":"minecraft",
			"versionId":"3.2",
			"name":"MR Pack",
			"summary":"summary",
			"files":[
				{"path":"mods/a.jar","hashes":{"sha1":"` + sha + `"},"fileSize":3,"downloads":["https://example.com/a.jar"]},
				{"path":"mods/server.jar","hashes":{"sha1":"` + sha + `"},"fileSize":3,"downloads":["https://example.com/s.jar"],"env":{"client":"unsupported","server":"required"}},
				{"path":"mods/client.jar","hashes":{"sha1":"` + sha + `"},"fileSize":3,"downloads":["https://example.com/c.jar"],"env":{"client":"required","server":"unsupported"}},
				{"path":"mods/never.jar","hashes":{"sha1":"` + sha + `"},"fileSize":3,"downloads":["https://example.com/n.jar"],"env":{"client":"unsupported","server":"unsupported"}}
			],
			"dependencies":{"minecraft":"1.20.1","fabric-loader":"0.15.0"}
		}`,
		"overrides/config/a.txt":         "a",
		"client-overrides/config/cl.txt": "cl",
	})
	m, err := Inspect(path)
	if err != nil {
		t.Fatalf("Inspect error: %v", err)
	}
	if m.Format != FormatModrinth || m.Name != "MR Pack" || m.Version != "3.2" || m.Description != "summary" || m.MCVersion != "1.20.1" || m.LoaderID != "fabric" || m.LoaderVersion != "0.15.0" {
		t.Fatalf("manifest = %+v", m)
	}
	if len(m.Files) != 3 {
		t.Fatalf("files = %+v", m.Files)
	}
	gotEnv := map[string]string{}
	for _, f := range m.Files {
		gotEnv[f.Path] = f.Env
		if f.SHA1 != sha || f.Size != 3 || f.URL == "" {
			t.Fatalf("file = %+v", f)
		}
	}
	wantEnv := map[string]string{"mods/a.jar": "", "mods/server.jar": "server", "mods/client.jar": "client"}
	if !reflect.DeepEqual(gotEnv, wantEnv) {
		t.Fatalf("env = %v, want %v", gotEnv, wantEnv)
	}
	ov := overrideDests(m)
	if ov["config/a.txt"] != "overrides/config/a.txt" || ov["config/cl.txt"] != "client-overrides/config/cl.txt" {
		t.Fatalf("overrides = %v", ov)
	}
}

func TestInspectModrinthErrors(t *testing.T) {
	cases := []string{
		`{"name":"x","versionId":"1","files":[],"dependencies":{}}`,
		`{"name":"x","versionId":"1","files":[],"dependencies":{"minecraft":"1.20.1","quilt-loader":"0.20"}}`,
		"not json",
	}
	for _, manifest := range cases {
		path := makeZip(t, map[string]string{"modrinth.index.json": manifest})
		if _, err := Inspect(path); !errors.Is(err, ErrInvalidPack) {
			t.Fatalf("Inspect(%s) err = %v, want ErrInvalidPack", manifest, err)
		}
	}
}

func TestInspectMCBBS(t *testing.T) {
	path := makeZip(t, map[string]string{
		"mcbbs.packmeta": `{
			"name":"MCBBS Pack","version":"1.0","author":"C","description":"d",
			"addons":[{"id":"game","version":"1.20.1"},{"id":"forge","version":"47.2.0"},{"id":"optifine","version":"HD_U_I1"}],
			"launchInfo":{"javaArgument":["-Xmx4G"],"launchArgument":["--demo"]}
		}`,
		"overrides/mods/b.jar": "b",
	})
	m, err := Inspect(path)
	if err != nil {
		t.Fatalf("Inspect error: %v", err)
	}
	if m.Format != FormatMCBBS || m.Name != "MCBBS Pack" || m.Version != "1.0" || m.Author != "C" || m.MCVersion != "1.20.1" || m.LoaderID != "forge" || m.LoaderVersion != "47.2.0" {
		t.Fatalf("manifest = %+v", m)
	}
	if ov := overrideDests(m); ov["mods/b.jar"] != "overrides/mods/b.jar" {
		t.Fatalf("overrides = %v", ov)
	}
}

func TestInspectMCBBSErrors(t *testing.T) {
	cases := []string{
		`{"name":"x","version":"1","addons":[{"id":"forge","version":"1"}]}`,
		`{"name":"x","version":"1","addons":[{"id":"game","version":"1.20.1"},{"id":"quilt","version":"1"}]}`,
		`{"name":"x","version":"1"}`,
	}
	for _, manifest := range cases {
		path := makeZip(t, map[string]string{"mcbbs.packmeta": manifest})
		if _, err := Inspect(path); !errors.Is(err, ErrInvalidPack) {
			t.Fatalf("Inspect(%s) err = %v, want ErrInvalidPack", manifest, err)
		}
	}
}
