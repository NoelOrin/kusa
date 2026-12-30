package modpack

import (
	"errors"
	"path/filepath"
	"testing"
)

func validManifest() Manifest {
	return Manifest{
		Format:    FormatModrinth,
		Name:      "Pack",
		MCVersion: "1.20.1",
		Files: []FileEntry{
			{Path: "mods/a.jar", URL: "https://example.com/a.jar", SHA1: "abc", Size: 3},
		},
		Overrides: []Override{{Source: "overrides/a.txt", Dest: "config/a.txt"}},
	}
}

func TestValidateOK(t *testing.T) {
	if err := Validate(validManifest()); err != nil {
		t.Fatalf("Validate valid manifest: %v", err)
	}
}

func TestValidateRejects(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Manifest)
	}{
		{"missing name", func(m *Manifest) { m.Name = "  " }},
		{"missing mc version", func(m *Manifest) { m.MCVersion = "" }},
		{"invalid loader", func(m *Manifest) { m.LoaderID = "quilt"; m.LoaderVersion = "1" }},
		{"loader without version", func(m *Manifest) { m.LoaderID = "fabric" }},
		{"duplicate file path", func(m *Manifest) {
			m.Files = append(m.Files, FileEntry{Path: "./mods//a.jar", URL: "https://example.com/b.jar"})
		}},
		{"invalid env", func(m *Manifest) { m.Files[0].Env = "both" }},
		{"missing url and ids", func(m *Manifest) { m.Files[0].URL = "" }},
		{"negative size", func(m *Manifest) { m.Files[0].Size = -1 }},
		{"bad file path", func(m *Manifest) { m.Files[0].Path = "../evil.jar" }},
		{"absolute file path", func(m *Manifest) { m.Files[0].Path = "/etc/passwd" }},
		{"bad override dest", func(m *Manifest) { m.Overrides[0].Dest = "../outside" }},
		{"bad override source", func(m *Manifest) { m.Overrides[0].Source = "/abs" }},
		{"duplicate override", func(m *Manifest) {
			m.Overrides = append(m.Overrides, Override{Source: "overrides/b.txt", Dest: "config/a.txt"})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validManifest()
			tc.mutate(&m)
			if err := Validate(m); !errors.Is(err, ErrInvalidPack) {
				t.Fatalf("Validate err = %v, want ErrInvalidPack", err)
			}
		})
	}
}

func TestValidateUnknownFormatUsesUnsupportedSentinel(t *testing.T) {
	m := validManifest()
	m.Format = ""
	if err := Validate(m); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("Validate err = %v, want ErrUnsupportedFormat", err)
	}
}

func TestOverridePath(t *testing.T) {
	dir := t.TempDir()
	got, err := OverridePath(dir, "config/a.txt")
	if err != nil {
		t.Fatalf("OverridePath error: %v", err)
	}
	want := filepath.Join(dir, "config", "a.txt")
	if got != want {
		t.Fatalf("OverridePath = %q, want %q", got, want)
	}
	for _, bad := range []string{"", ".", "..", "../x", "/abs", "C:/x", "a/../../x", "bad\x00name"} {
		if _, err := OverridePath(dir, bad); err == nil {
			t.Fatalf("OverridePath(%q) should fail", bad)
		}
	}
	if _, err := OverridePath("", "a.txt"); err == nil {
		t.Fatal("OverridePath with empty instanceDir should fail")
	}
}
