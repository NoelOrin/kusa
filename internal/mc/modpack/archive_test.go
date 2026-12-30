package modpack

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestUnwrapNested(t *testing.T) {
	inner := makeZipBytes(t, map[string]string{
		"modrinth.index.json": `{"name":"Inner","versionId":"1","files":[],"dependencies":{"minecraft":"1.20.1"}}`,
	})
	outer := makeZip(t, map[string]string{
		"readme.txt":  "outer",
		"modpack.zip": string(inner),
	})
	ctx := context.Background()
	path, cleanup, err := Unwrap(ctx, outer, 2)
	if err != nil {
		t.Fatalf("Unwrap error: %v", err)
	}
	if path == outer {
		t.Fatal("Unwrap should return nested archive path")
	}
	m, err := Inspect(path)
	if err != nil {
		t.Fatalf("Inspect nested error: %v", err)
	}
	if m.Name != "Inner" || m.Format != FormatModrinth {
		t.Fatalf("nested manifest = %+v", m)
	}
	cleanup()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("cleanup should remove temp archive, stat err = %v", err)
	}
}

func TestUnwrapNestedInSubdirectory(t *testing.T) {
	inner := makeZipBytes(t, map[string]string{"mcbbs.packmeta": `{"name":"In","addons":[{"id":"game","version":"1.20.1"}]}`})
	outer := makeZip(t, map[string]string{"wrapper/modpack.mrpack": string(inner)})
	path, cleanup, err := Unwrap(context.Background(), outer, 2)
	if err != nil {
		t.Fatalf("Unwrap error: %v", err)
	}
	defer cleanup()
	m, err := Inspect(path)
	if err != nil || m.Format != FormatMCBBS {
		t.Fatalf("Inspect nested = %+v, %v", m, err)
	}
}

func TestUnwrapDepthLimit(t *testing.T) {
	level3 := makeZipBytes(t, map[string]string{"manifest.json": `{"name":"x","minecraft":{"version":"1.20.1"},"files":[]}`})
	level2 := makeZipBytes(t, map[string]string{"modpack.zip": string(level3)})
	outer := makeZip(t, map[string]string{"modpack.zip": string(level2)})
	if _, _, err := Unwrap(context.Background(), outer, 1); !errors.Is(err, ErrInvalidPack) {
		t.Fatalf("Unwrap depth limit err = %v, want ErrInvalidPack", err)
	}
	path, cleanup, err := Unwrap(context.Background(), outer, 2)
	if err != nil {
		t.Fatalf("Unwrap depth 2 error: %v", err)
	}
	defer cleanup()
	if _, err := Inspect(path); err != nil {
		t.Fatalf("Inspect depth 2 error: %v", err)
	}
}

func TestUnwrapNoNestedAndCorrupt(t *testing.T) {
	plain := makeZip(t, map[string]string{"modpack.json": `{"name":"x","gameVersion":"1.20.1"}`})
	path, cleanup, err := Unwrap(context.Background(), plain, 2)
	if err != nil {
		t.Fatalf("Unwrap plain error: %v", err)
	}
	if path != plain {
		t.Fatalf("Unwrap plain path = %q, want original", path)
	}
	cleanup()

	bad := filepath.Join(t.TempDir(), "bad.zip")
	if err := os.WriteFile(bad, []byte("bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Unwrap(context.Background(), bad, 2); !errors.Is(err, ErrInvalidPack) {
		t.Fatalf("Unwrap corrupt err = %v, want ErrInvalidPack", err)
	}
}
