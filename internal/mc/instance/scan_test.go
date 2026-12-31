package instance

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestScanReportsCorruptAlongsideValid(t *testing.T) {
	m := newManager(t)
	if _, err := m.Create(context.Background(), Instance{Name: "alpha", VersionID: "1.20.4"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Create(context.Background(), Instance{Name: "beta", VersionID: "1.21"}); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(m.VersionsRoot(), "broken")
	if err := os.MkdirAll(broken, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, MetaFileName), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, "broken.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(m.VersionsRoot(), "missing-meta")
	if err := os.MkdirAll(missing, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(missing, "missing-meta.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(missing, MetaFileName), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := m.List(context.Background())
	if !errors.Is(err, ErrCorruptMetadata) {
		t.Fatalf("坏元数据应显式报告 ErrCorruptMetadata，得到 %v", err)
	}
	for _, name := range []string{"broken", "missing-meta"} {
		if !containsSubstring(err.Error(), name) {
			t.Fatalf("错误应包含 %q: %v", name, err)
		}
	}
	if len(got) != 2 || got[0].Name != "alpha" || got[1].Name != "beta" {
		t.Fatalf("有效实例应完整返回: %+v", got)
	}
}

func TestScanMissingRootIsEmpty(t *testing.T) {
	m := newManager(t)
	got, err := m.List(context.Background())
	if err != nil || len(got) != 0 {
		t.Fatalf("根目录不存在应返回空切片与 nil，得到 %+v %v", got, err)
	}
}

func TestScanContextCancel(t *testing.T) {
	m := newManager(t)
	if _, err := m.Create(context.Background(), Instance{Name: "a", VersionID: "1.20.4"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := m.List(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func containsSubstring(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexString(s, sub) >= 0)
}

func indexString(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
