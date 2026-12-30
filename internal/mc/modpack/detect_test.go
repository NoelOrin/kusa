package modpack

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSniff(t *testing.T) {
	cases := []struct {
		name  string
		names []string
		want  Format
	}{
		{name: "empty", names: nil, want: ""},
		{name: "unknown", names: []string{"readme.txt", "foo/bar.txt"}, want: ""},
		{name: "archive", names: []string{".minecraft/versions/1.20.1/1.20.1.json", ".minecraft/mods/a.jar"}, want: FormatArchive},
		{name: "archive root versions", names: []string{"versions/1.20.1/1.20.1.json"}, want: FormatArchive},
		{name: "hmcl", names: []string{"modpack.json", "minecraft/mods/a.jar"}, want: FormatHMCL},
		{name: "multimc", names: []string{"mmc-pack.json", "instance.cfg"}, want: FormatMultiMC},
		{name: "modrinth", names: []string{"modrinth.index.json", "overrides/a.txt"}, want: FormatModrinth},
		{name: "curseforge", names: []string{"manifest.json", "overrides/a.txt"}, want: FormatCurseForge},
		{name: "mcbbs packmeta", names: []string{"mcbbs.packmeta", "overrides/a.txt"}, want: FormatMCBBS},
		{name: "wrapped hmcl", names: []string{"pack/modpack.json", "pack/minecraft/a.txt"}, want: FormatHMCL},
		{name: "priority mcbbs over manifest", names: []string{"mcbbs.packmeta", "manifest.json"}, want: FormatMCBBS},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Sniff(tc.names); got != tc.want {
				t.Fatalf("Sniff(%v) = %q, want %q", tc.names, got, tc.want)
			}
		})
	}
}

func TestInspectCorruptArchive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.zip")
	if err := os.WriteFile(path, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(path); !errors.Is(err, ErrInvalidPack) {
		t.Fatalf("Inspect corrupt err = %v, want ErrInvalidPack", err)
	}
}

func TestInspectUnknownFormat(t *testing.T) {
	path := makeZip(t, map[string]string{"readme.txt": "hi"})
	if _, err := Inspect(path); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("Inspect unknown err = %v, want ErrUnsupportedFormat", err)
	}
}

func TestInspectWrapperDirectory(t *testing.T) {
	path := makeZip(t, map[string]string{
		"wrapper/modpack.json":         `{"name":"Wrapped","gameVersion":"1.20.1"}`,
		"wrapper/minecraft/mods/a.jar": "a",
	})
	if got := Sniff([]string{"wrapper/modpack.json", "wrapper/minecraft/mods/a.jar"}); got != FormatHMCL {
		t.Fatalf("Sniff wrapped = %q", got)
	}
	m, err := Inspect(path)
	if err != nil {
		t.Fatalf("Inspect wrapped error: %v", err)
	}
	if m.Format != FormatHMCL || m.Name != "Wrapped" || m.MCVersion != "1.20.1" {
		t.Fatalf("manifest = %+v", m)
	}
	ov := overrideDests(m)
	if ov["mods/a.jar"] != "wrapper/minecraft/mods/a.jar" {
		t.Fatalf("overrides = %v", ov)
	}
}

func TestInspectManifestJSONDetectsMCBBS(t *testing.T) {
	path := makeZip(t, map[string]string{
		"manifest.json":   `{"name":"M","version":"1","addons":[{"id":"game","version":"1.20.1"}],"overrides":[]}`,
		"overrides/a.txt": "a",
	})
	if got := Sniff([]string{"manifest.json", "overrides/a.txt"}); got != FormatCurseForge {
		t.Fatalf("Sniff manifest.json = %q", got)
	}
	m, err := Inspect(path)
	if err != nil {
		t.Fatalf("Inspect error: %v", err)
	}
	if m.Format != FormatMCBBS || m.MCVersion != "1.20.1" {
		t.Fatalf("manifest = %+v", m)
	}
}
