package version

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestMavenToPath(t *testing.T) {
	got, err := MavenToPath("org.ow2.asm:asm:9.6")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join("org", "ow2", "asm", "asm", "9.6", "asm-9.6.jar")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestMavenToPathClassifier(t *testing.T) {
	got, err := MavenToPath("org.lwjgl:lwjgl:3.3.1:natives-macos-arm64")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(got, filepath.Join("org", "lwjgl", "lwjgl", "3.3.1", "lwjgl-3.3.1-natives-macos-arm64.jar")) {
		t.Fatalf("got %q", got)
	}
}

func TestMavenToPathRejectsInvalid(t *testing.T) {
	for _, maven := range []string{"", "group:artifact", "group::1.0", ":artifact:1.0", "group:artifact:", "a:b:1:cls:extra"} {
		if _, err := MavenToPath(maven); err == nil {
			t.Fatalf("坐标 %q 应被拒绝", maven)
		}
	}
}

func TestLibraryPath(t *testing.T) {
	got, err := LibraryPath("/game", "org.ow2.asm:asm:9.6")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join("/game", "libraries", "org", "ow2", "asm", "asm", "9.6", "asm-9.6.jar")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
