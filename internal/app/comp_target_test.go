package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/ui"
)

func TestDataPackDirValidatesWorldInsideSaves(t *testing.T) {
	savesDir := t.TempDir()
	world := filepath.Join(savesDir, "WorldA")
	if err := os.MkdirAll(world, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(world, "level.dat"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := dataPackDir(savesDir, "WorldA")
	if err != nil || got != filepath.Join(world, "datapacks") {
		t.Fatalf("dataPackDir = %q, %v", got, err)
	}
	for _, bad := range []string{"", "..", "../x", "NoSuchWorld"} {
		if _, err := dataPackDir(savesDir, bad); err == nil {
			t.Fatalf("非法或不存在的存档 %q 不应通过", bad)
		}
	}
}

func TestInstallCompDataPackRejectsMissingWorldBeforeNetwork(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdCreateInstance(context.Background(), "dp-inst", "1.20.4"); err != nil {
		t.Fatal(err)
	}
	err := a.cmdInstallComp(context.Background(), ui.CompInstallRequest{
		Source: "modrinth", ProjectType: "datapack", ProjectID: "P", FileID: "F", Instance: "dp-inst",
	})
	if err == nil || !strings.Contains(err.Error(), "存档") {
		t.Fatalf("缺少目标存档应返回明确错误，实际 err=%v", err)
	}
	if active := a.cmdSnapshotTasks().Active; active != 0 {
		t.Fatalf("非法目标不应创建下载任务: active=%d", active)
	}
}
