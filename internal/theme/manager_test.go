package theme

import (
	"path/filepath"
	"sync"
	"testing"
)

func TestManagerInitialModeFromTheme(t *testing.T) {
	cases := map[Mode]Mode{
		ModeLight:  ModeLight,
		ModeDark:   ModeDark,
		ModeSystem: ModeSystem,
	}
	for input, want := range cases {
		spec := Default()
		spec.Mode = input

		m, err := NewManager(spec, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if got := m.Mode(); got != want {
			t.Fatalf("mode %q -> %q, want %q", input, got, want)
		}
	}
}

func TestManagerSetMode(t *testing.T) {
	m, err := NewManager(Default(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if err := m.SetMode(ModeDark); err != nil {
		t.Fatal(err)
	}
	if m.Mode() != ModeDark {
		t.Fatalf("Mode = %q", m.Mode())
	}

	if err := m.SetMode(ModeLight); err != nil {
		t.Fatal(err)
	}
	if m.Mode() != ModeLight {
		t.Fatalf("Mode = %q", m.Mode())
	}

	if err := m.SetMode(ModeSystem); err != nil {
		t.Fatal(err)
	}
	if m.Mode() != ModeSystem {
		t.Fatalf("Mode = %q", m.Mode())
	}
}

func TestManagerSetModeRejectsUnknown(t *testing.T) {
	m, err := NewManager(Default(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetMode("sepia"); err == nil {
		t.Fatal("未知 mode 应报错")
	}
}

func TestManagerSetReplacesTheme(t *testing.T) {
	m, err := NewManager(Default(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	next := Default()
	next.Name = "branded"
	next.Brand = "#ff0000"
	if err := m.Set(next); err != nil {
		t.Fatal(err)
	}
	if m.Current().Theme.Name != "branded" {
		t.Fatalf("主题未替换: %q", m.Current().Theme.Name)
	}
}

func TestManagerSetRejectsBrokenTheme(t *testing.T) {
	m, err := NewManager(Default(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	bad := Default()
	bad.Appearance.Background = "nope.png"
	if err := m.Set(bad); err == nil {
		t.Fatal("坏主题应报错")
	}
	// 失败不应破坏当前可用主题。
	if m.Current().Theme.Name != "default" {
		t.Fatalf("失败后当前主题被破坏: %q", m.Current().Theme.Name)
	}
}

func TestManagerResolvesRelativeBackground(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "bg.png"))

	spec := Default()
	spec.Appearance.Background = "bg.png"

	m, err := NewManager(spec, dir)
	if err != nil {
		t.Fatal(err)
	}
	if m.Current().Background == nil {
		t.Fatal("背景图未加载")
	}
}

func TestManagerConcurrentAccess(t *testing.T) {
	m, err := NewManager(Default(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = m.SetMode(ModeDark)
			_ = m.Mode()
			_ = m.Current()
		}()
	}
	wg.Wait()
}
