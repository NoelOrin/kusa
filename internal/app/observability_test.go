package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/mc/launch"
	"github.com/NoelOrin/kusa/internal/mc/launch/analysis"
	"github.com/NoelOrin/kusa/internal/mc/link"
	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/store"
	"github.com/NoelOrin/kusa/internal/ui"
)

type obsFakeOS struct {
	*fakeOS
	clipboard   string
	openURLErr  error
	startedPath string
	stoppedPID  int
}

func (f *obsFakeOS) SetText(_ context.Context, text string) error { f.clipboard = text; return nil }
func (f *obsFakeOS) OpenURL(_ context.Context, _ string) error    { return f.openURLErr }
func (f *obsFakeOS) Protect(b []byte) ([]byte, error)             { return b, nil }
func (f *obsFakeOS) Unprotect(b []byte) ([]byte, error)           { return b, nil }
func (f *obsFakeOS) StartDetachedProcess(_ context.Context, spec platform.ProcessSpec) (int, error) {
	f.startedPath = spec.Path
	return 9001, nil
}
func (f *obsFakeOS) StopProcess(_ context.Context, pid int) error { f.stoppedPID = pid; return nil }

func TestObservabilityAppCommands(t *testing.T) {
	a, fake := newTestApp(t)
	f := &obsFakeOS{fakeOS: fake}
	a.Platform = f
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	ctx := context.Background()
	if err := a.cmdCopyText(ctx, "hello logs"); err != nil || f.clipboard != "hello logs" {
		t.Fatalf("cmdCopyText clipboard=%q err=%v", f.clipboard, err)
	}
	f.openURLErr = errors.New("no browser")
	if err := a.cmdOpenURL(ctx, "https://github.com/NoelOrin/kusa/issues"); err == nil {
		t.Fatal("cmdOpenURL should surface platform failure for UI fallback")
	}
	if err := a.cmdJoinRoom(ctx, "123456"); err == nil || !errors.Is(err, link.ErrUnsupported) {
		t.Fatalf("cmdJoinRoom err = %v, want link.ErrUnsupported", err)
	}
	if st, err := a.cmdTunnelStatus(ctx); err != nil || st.Running {
		t.Fatalf("initial TunnelStatus = %+v err=%v", st, err)
	}

	binDir := t.TempDir()
	bin := filepath.Join(binDir, "easytier-core")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(a.SecretsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := store.PutSecret(ctx, a.SecretsDir, f, "easytier_key", []byte("net-secret")); err != nil {
		t.Fatalf("PutSecret key: %v", err)
	}
	if err := store.PutSecret(ctx, a.SecretsDir, f, "easytier_binary", []byte(bin)); err != nil {
		t.Fatalf("PutSecret binary: %v", err)
	}
	if err := a.cmdStartTunnel(ctx, "team-net"); err != nil {
		t.Fatalf("cmdStartTunnel: %v", err)
	}
	st, err := a.cmdTunnelStatus(ctx)
	if err != nil || !st.Running || st.Network != "team-net" {
		t.Fatalf("TunnelStatus after start = %+v err=%v", st, err)
	}
	if err := a.cmdStartTunnel(ctx, "other-net"); !errors.Is(err, link.ErrTunnelAlreadyRunning) {
		t.Fatalf("duplicate start err = %v", err)
	}
	if err := a.cmdStopTunnel(ctx); err != nil || f.stoppedPID != 9001 {
		t.Fatalf("cmdStopTunnel pid=%d err=%v", f.stoppedPID, err)
	}
	if st, err := a.cmdTunnelStatus(ctx); err != nil || st.Running {
		t.Fatalf("TunnelStatus after stop = %+v err=%v", st, err)
	}
	_ = ui.TunnelView{}
}

func TestCrashDiagnosisPersistedAndBackfilled(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(a.LogsDir, "session.log")
	if err := os.MkdirAll(a.LogsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, []byte("[12:00:00] [main/ERROR]: java.lang.OutOfMemoryError: Java heap space\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.Bus.Publish(event.TopicLaunchExit, launch.ExitEvent{
		SessionID: "inst", State: launch.StateCrashed, ExitCode: 1,
		Cause: analysis.CauseOutOfMemory, Evidence: []string{"OutOfMemoryError: Java heap space"},
		LogPath: logPath,
	})
	a.loadCrashes()
	if len(a.UI.Crashes) == 0 {
		t.Fatal("expected persisted crash")
	}
	c := a.UI.Crashes[len(a.UI.Crashes)-1]
	if c.Cause != string(analysis.CauseOutOfMemory) || len(c.Evidence) == 0 || c.LogPath != logPath {
		t.Fatalf("crash view missing diagnosis: %+v", c)
	}
	// 模拟旧版缺少 Cause/Evidence 的记录，验证从日志文件重新分析补全。
	if err := os.WriteFile(filepath.Join(a.LogsDir, "crash-legacy.json"),
		[]byte(`{"at":1,"instance":"old","reason":"exit code 1","logPath":"`+logPath+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	a.loadCrashes()
	foundLegacy := false
	for _, cr := range a.UI.Crashes {
		if cr.Instance == "old" {
			foundLegacy = true
			if cr.Cause != string(analysis.CauseOutOfMemory) || len(cr.Evidence) == 0 {
				t.Fatalf("legacy crash was not diagnosed: %+v", cr)
			}
		}
	}
	if !foundLegacy || !strings.Contains(c.LogPath, "session.log") {
		t.Fatalf("legacy crash missing: %+v", a.UI.Crashes)
	}
}
