package app

import (
	"context"
	"testing"

	"github.com/NoelOrin/kusa/internal/mc/launch"
)

func TestSessionCommandsRequireRunningSession(t *testing.T) {
	a, _ := newTestApp(t)
	if views := a.cmdListSessions(); len(views) != 0 {
		t.Fatalf("初始会话快照应为空: %+v", views)
	}
	ctx := context.Background()
	if err := a.cmdCancelLaunch(ctx, "missing"); err == nil {
		t.Fatal("不存在的会话应报错")
	}
	if err := a.cmdKillLaunch(ctx, "missing"); err == nil {
		t.Fatal("不存在的会话应报错")
	}
	if err := a.cmdExportStack(ctx, "missing", "/tmp/x.txt"); err == nil {
		t.Fatal("不存在的会话应报错")
	}
	if err := a.cmdExportStack(ctx, "missing", ""); err == nil {
		t.Fatal("空导出路径应报错")
	}
	a.sessions["idle"] = launch.NewSession(launch.Options{SessionID: "idle"}, nil)
	views := a.cmdListSessions()
	if len(views) != 1 || views[0].Instance != "idle" || views[0].State != string(launch.StateIdle) {
		t.Fatalf("会话快照 = %+v", views)
	}
}
