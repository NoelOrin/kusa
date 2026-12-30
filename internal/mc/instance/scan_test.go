package instance

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScanReportsCorruptAlongsideValid(t *testing.T) {
	m := newManager(t)
	if _, err := m.Create(context.Background(), Instance{Name: "alpha", VersionID: "1.20.4"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Create(context.Background(), Instance{Name: "beta", VersionID: "1.21"}); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(m.InstancesRoot, "broken")
	if err := os.MkdirAll(broken, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, MetaFileName), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(m.InstancesRoot, "missing-meta")
	if err := os.MkdirAll(missing, 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := m.Scan(context.Background())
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
	got, err := m.Scan(context.Background())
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
	if _, err := m.Scan(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestAutoCategorize(t *testing.T) {
	insts := []Instance{
		{Name: "b", VersionID: "1.20.4", Isolated: true},
		{Name: "a", VersionID: "fabric-1.20.1", Isolated: true},
		{Name: "c", VersionID: "1.20.4", Isolated: false},
		{Name: "d", VersionID: "weird", Isolated: true},
	}
	groups := AutoCategorize(insts, []string{"1.20.4", "1.21"})
	if len(groups["1.20/isolated"]) != 2 || groups["1.20/isolated"][0] != "a" || groups["1.20/isolated"][1] != "b" {
		t.Fatalf("1.20 隔离分组 = %+v", groups["1.20/isolated"])
	}
	if len(groups["1.20/shared"]) != 1 || groups["1.20/shared"][0] != "c" {
		t.Fatalf("1.20 共享分组 = %+v", groups["1.20/shared"])
	}
	if len(groups["unknown/isolated"]) != 1 || groups["unknown/isolated"][0] != "d" {
		t.Fatalf("未知版本分组 = %+v", groups["unknown/isolated"])
	}
}

func TestSort(t *testing.T) {
	t0 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)
	insts := []Instance{
		{Name: "b", VersionID: "1.21", UpdatedAt: t0},
		{Name: "a", VersionID: "1.20.4", UpdatedAt: t1},
	}
	byName := Sort(insts, "name")
	if byName[0].Name != "a" {
		t.Fatalf("按名排序失败: %+v", byName)
	}
	byUpdate := Sort(insts, "updated")
	if byUpdate[0].Name != "a" {
		t.Fatalf("按更新时间排序失败: %+v", byUpdate)
	}
	byVersion := Sort(insts, "version")
	if byVersion[0].VersionID != "1.20.4" {
		t.Fatalf("按版本排序失败: %+v", byVersion)
	}
	if insts[0].Name != "b" {
		t.Fatal("Sort 不应修改输入切片")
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
