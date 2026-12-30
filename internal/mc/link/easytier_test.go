package link

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeStarter struct {
	path        string
	args        []string
	env         []string
	pid         int
	stoppedPIDs []int
}

func (f *fakeStarter) Start(ctx context.Context, path string, args, env []string) error {
	f.path = path
	f.args = append([]string(nil), args...)
	f.env = append([]string(nil), env...)
	return nil
}

func (f *fakeStarter) StopProcess(ctx context.Context, pid int) error {
	f.stoppedPIDs = append(f.stoppedPIDs, pid)
	return nil
}

type fakeProcessStarter struct {
	fakeStarter
}

func (f *fakeProcessStarter) StartProcess(ctx context.Context, path string, args, env []string) (int, error) {
	f.path = path
	f.args = append([]string(nil), args...)
	f.env = append([]string(nil), env...)
	return f.pid, nil
}

func fakeBinary(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "easytier-core")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write fake binary: %v", err)
	}
	return path
}

func TestExternalTunnelStartStopStatus(t *testing.T) {
	ctx := context.Background()
	stateFile := filepath.Join(t.TempDir(), "cache", "easytier.json")
	starter := &fakeProcessStarter{fakeStarter: fakeStarter{pid: 4242}}
	tun := &ExternalTunnel{Starter: starter, StateFile: stateFile}
	cfg := TunnelConfig{Binary: fakeBinary(t), Network: "mynet", Key: "secret", Relay: true, Port: 25565}
	if err := tun.Start(ctx, cfg); err != nil {
		t.Fatalf("Start error: %v", err)
	}
	if starter.path != cfg.Binary {
		t.Fatalf("path = %q", starter.path)
	}
	joined := strings.Join(starter.args, " ")
	for _, want := range []string{"--no-tun", "--network-name mynet", "--network-secret secret", "--relay", "--tcp-whitelist 25565", "--udp-whitelist 25565"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args %q missing %q", joined, want)
		}
	}
	envJoined := strings.Join(starter.env, "\n")
	if !strings.Contains(envJoined, "EASYTIER_NETWORK_SECRET=secret") {
		t.Fatalf("env missing secret: %v", starter.env)
	}
	status, err := tun.Status(ctx)
	if err != nil {
		t.Fatalf("Status error: %v", err)
	}
	if !status.Running {
		t.Fatalf("status = %+v, want running", status)
	}
	if err := tun.Stop(ctx); err != nil {
		t.Fatalf("Stop error: %v", err)
	}
	if len(starter.stoppedPIDs) != 1 || starter.stoppedPIDs[0] != 4242 {
		t.Fatalf("stopped pids = %v, want [4242]", starter.stoppedPIDs)
	}
	status, err = tun.Status(ctx)
	if err != nil {
		t.Fatalf("Status after stop error: %v", err)
	}
	if status.Running {
		t.Fatalf("status after stop = %+v, want stopped", status)
	}
}

func TestExternalTunnelBinaryNotFound(t *testing.T) {
	tun := &ExternalTunnel{Starter: &fakeStarter{}, StateFile: filepath.Join(t.TempDir(), "state.json")}
	err := tun.Start(context.Background(), TunnelConfig{Binary: filepath.Join(t.TempDir(), "missing"), Network: "n", Key: "k"})
	if !errors.Is(err, ErrBinaryNotFound) {
		t.Fatalf("Start missing binary err = %v, want ErrBinaryNotFound", err)
	}
}

func TestExternalTunnelStatusUnavailable(t *testing.T) {
	tun := &ExternalTunnel{Starter: &fakeStarter{}, StateFile: filepath.Join(t.TempDir(), "missing.json")}
	st, err := tun.Status(context.Background())
	if err != nil || st.Running {
		t.Fatalf("Status with missing state = (%+v, %v), want stopped empty snapshot", st, err)
	}
	if err := tun.Stop(context.Background()); err != nil {
		t.Fatalf("Stop with missing state should be nil, got %v", err)
	}
}

func TestExternalTunnelRejectsDuplicateStartAndRecordsNetwork(t *testing.T) {
	ctx := context.Background()
	stateFile := filepath.Join(t.TempDir(), "easytier.json")
	starter := &fakeProcessStarter{fakeStarter: fakeStarter{pid: 4242}}
	tun := &ExternalTunnel{Starter: starter, StateFile: stateFile}
	cfg := TunnelConfig{Binary: fakeBinary(t), Network: "alpha", Key: "secret"}
	if err := tun.Start(ctx, cfg); err != nil {
		t.Fatalf("Start: %v", err)
	}
	st, err := tun.Status(ctx)
	if err != nil || !st.Running || st.Network != "alpha" {
		t.Fatalf("Status = %+v, err=%v", st, err)
	}
	err = tun.Start(ctx, TunnelConfig{Binary: cfg.Binary, Network: "beta", Key: "secret"})
	if !errors.Is(err, ErrTunnelAlreadyRunning) {
		t.Fatalf("duplicate Start err = %v, want ErrTunnelAlreadyRunning", err)
	}
	// 重复停止后再次停止均幂等成功。
	if err := tun.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if err := tun.Stop(ctx); err != nil {
		t.Fatalf("second Stop: %v", err)
	}
	st, err = tun.Status(ctx)
	if err != nil || st.Running || st.Network != "" {
		t.Fatalf("Status after Stop = %+v, err=%v", st, err)
	}
}

func TestExternalTunnelStopUnsupported(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(stateFile, []byte(`{"running":true,"pid":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// 只实现 Start 的启动器无法停止进程，应明确返回 ErrUnsupported。
	tun := &ExternalTunnel{Starter: &onlyStart{}, StateFile: stateFile}
	if err := tun.Stop(context.Background()); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Stop err = %v, want ErrUnsupported", err)
	}
}

type onlyStart struct{}

func (onlyStart) Start(ctx context.Context, path string, args, env []string) error { return nil }

func TestUnsupportedRoomClient(t *testing.T) {
	var client RoomClient = UnsupportedRoomClient{}
	if _, err := client.Join(context.Background(), "123456"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Join err = %v", err)
	}
	if err := client.Leave(context.Background()); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Leave err = %v", err)
	}
	if _, err := client.Peers(context.Background()); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Peers err = %v", err)
	}
}
