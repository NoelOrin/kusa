package launch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/mc/auth"
	"github.com/NoelOrin/kusa/internal/mc/launch/analysis"
	"github.com/NoelOrin/kusa/internal/mc/version"
	"github.com/NoelOrin/kusa/internal/platform"
)

type fakeProvider struct {
	method          auth.Method
	validateErr     error
	refreshIdentity auth.Identity
	refreshErr      error
	validateCalls   int
	refreshCalls    int
}

func (p *fakeProvider) Method() auth.Method { return p.method }

func (p *fakeProvider) Login(context.Context, auth.LoginRequest) (auth.Identity, error) {
	return auth.Identity{}, auth.ErrUnsupportedMethod
}

func (p *fakeProvider) Validate(context.Context, auth.Token) error {
	p.validateCalls++
	return p.validateErr
}

func (p *fakeProvider) Refresh(context.Context, auth.Token) (auth.Identity, error) {
	p.refreshCalls++
	if p.refreshErr != nil {
		return auth.Identity{}, p.refreshErr
	}
	return p.refreshIdentity, nil
}

type eventSink struct {
	mu        sync.Mutex
	outputs   []OutputEvent
	exits     []ExitEvent
	active    atomic.Int32
	reentered atomic.Bool
}

func subscribeSink(bus *event.Bus) *eventSink {
	s := &eventSink{}
	bus.Subscribe(event.TopicLaunchOutput, func(payload any) {
		if s.active.Add(1) > 1 {
			s.reentered.Store(true)
		}
		time.Sleep(50 * time.Microsecond)
		s.active.Add(-1)
		evt := payload.(OutputEvent)
		s.mu.Lock()
		s.outputs = append(s.outputs, evt)
		s.mu.Unlock()
	})
	bus.Subscribe(event.TopicLaunchExit, func(payload any) {
		evt := payload.(ExitEvent)
		s.mu.Lock()
		s.exits = append(s.exits, evt)
		s.mu.Unlock()
	})
	return s
}

func (s *eventSink) snapshot() ([]OutputEvent, []ExitEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]OutputEvent(nil), s.outputs...), append([]ExitEvent(nil), s.exits...)
}

func fakeJavaScriptFile(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("伪 java 脚本依赖 POSIX shell，Windows 上跳过")
	}
	path := filepath.Join(t.TempDir(), "fake-java")
	script := "#!/bin/sh\n" + body + "\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func offlineIdentity(t *testing.T) auth.Identity {
	t.Helper()
	id, err := auth.NewOfflineProvider().Login(context.Background(), auth.LoginRequest{Username: "Steve"})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func sessionOptions(t *testing.T, script string, id auth.Identity) Options {
	t.Helper()
	dir := t.TempDir()
	return Options{
		JavaPath:      script,
		Classpath:     "dummy.jar",
		MemoryMB:      512,
		GameDir:       dir,
		LogDir:        filepath.Join(dir, "logs"),
		SessionID:     "test-session",
		Auth:          id,
		GPUPreference: platform.GPUAuto,
		Env:           &version.Environment{OS: "darwin", Arch: "arm64"},
		Manifest: version.Manifest{
			ID:        "1.20.4",
			MainClass: "net.minecraft.client.main.Main",
			Arguments: &version.Arguments{
				Game: []version.Argument{
					{Value: "--username"},
					{Value: "${auth_player_name}"},
					{Value: "--accessToken"},
					{Value: "${auth_access_token}"},
					{Value: "--uuid"},
					{Value: "${auth_uuid}"},
				},
			},
		},
	}
}

func TestBuildIncludesAuthVars(t *testing.T) {
	opts := baseOptions()
	opts.Manifest.Arguments.Game = append(opts.Manifest.Arguments.Game,
		version.Argument{Value: "--accessToken"},
		version.Argument{Value: "${auth_access_token}"},
		version.Argument{Value: "--uuid"},
		version.Argument{Value: "${auth_uuid}"},
	)
	opts.Auth = auth.Identity{
		Account: auth.Account{
			Username: "Alex",
			UUID:     "01234567-89AB-CDEF-0123-456789ABCDEF",
			Method:   auth.MethodMicrosoft,
		},
		Token: auth.Token{AccessToken: "tok-123", Method: auth.MethodMicrosoft},
	}
	cmd, err := Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cmd.Args, " ")
	for _, want := range []string{"--username Alex", "0123456789abcdef0123456789abcdef", "tok-123"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("缺少 %q: %s", want, joined)
		}
	}
}

func TestSessionCapturesNewCrashReportPath(t *testing.T) {
	script := fakeJavaScriptFile(t, "mkdir -p crash-reports && printf '---- Minecraft Crash Report ----\\njava.lang.OutOfMemoryError\\n' > crash-reports/crash-new.txt && echo '[12:00:00] [main/ERROR]: java.lang.OutOfMemoryError: Java heap space' >&2 && exit 1")
	opts := sessionOptions(t, script, offlineIdentity(t))
	opts.AuthProvider = auth.NewOfflineProvider()
	bus := event.NewBus()
	sink := subscribeSink(bus)
	s := NewSession(opts, bus)
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	res := s.Wait()
	if res.CrashReportPath == "" || filepath.Base(res.CrashReportPath) != "crash-new.txt" {
		t.Fatalf("CrashReportPath = %q", res.CrashReportPath)
	}
	_, exits := sink.snapshot()
	if len(exits) != 1 || exits[0].CrashReportPath != res.CrashReportPath {
		t.Fatalf("exit event CrashReportPath = %+v, want %q", exits, res.CrashReportPath)
	}
}

func TestSessionPublishesOutputAndExit(t *testing.T) {
	script := fakeJavaScriptFile(t, "echo '[12:00:00] [main/INFO]: hello from fake'\necho '[12:00:00] [main/ERROR]: java.lang.OutOfMemoryError: Java heap space' >&2\nexit 1")
	opts := sessionOptions(t, script, offlineIdentity(t))
	opts.AuthProvider = auth.NewOfflineProvider()
	bus := event.NewBus()
	sink := subscribeSink(bus)
	s := NewSession(opts, bus)
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	res := s.Wait()
	if res.State != StateCrashed || res.ExitCode != 1 {
		t.Fatalf("result = %+v", res)
	}
	if res.Diagnosis.Cause != analysis.CauseOutOfMemory {
		t.Fatalf("diagnosis = %+v", res.Diagnosis)
	}
	if res.LogPath == "" {
		t.Fatal("应写入日志文件")
	}
	if _, err := os.Stat(res.LogPath); err != nil {
		t.Fatalf("日志文件不存在: %v", err)
	}
	if s.State() != StateCrashed {
		t.Fatalf("State = %q", s.State())
	}
	outputs, exits := sink.snapshot()
	if len(outputs) != 2 {
		t.Fatalf("outputs = %+v", outputs)
	}
	if outputs[0].Seq != 1 || outputs[1].Seq != 2 {
		t.Fatalf("Seq 不递增: %+v", outputs)
	}
	// stdout 与 stderr 分属两条管道，先后顺序由调度决定，不假设哪一行先到；
	// 只要求两行都发布且序号递增（上面已校验）。
	joined := outputs[0].Line + "\n" + outputs[1].Line
	for _, want := range []string{"hello from fake", "java.lang.OutOfMemoryError: Java heap space"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("缺少 %q: %s", want, joined)
		}
	}
	if len(exits) != 1 {
		t.Fatalf("exits = %+v", exits)
	}
	got := exits[0]
	if got.SessionID != "test-session" || got.State != StateCrashed || got.Cause != analysis.CauseOutOfMemory || got.ExitCode != 1 {
		t.Fatalf("exit = %+v", got)
	}
	if got.LogPath != res.LogPath || got.Duration <= 0 || len(got.Evidence) == 0 {
		t.Fatalf("exit = %+v", got)
	}
}

func TestSessionLogFileScrubbed(t *testing.T) {
	script := fakeJavaScriptFile(t, "echo '[12:00:00] [main/INFO]: token=supersecret-token value'")
	opts := sessionOptions(t, script, auth.Identity{
		Account: auth.Account{Username: "Steve", UUID: "01234567-89ab-cdef-0123-456789abcdef", Method: auth.MethodMicrosoft},
		Token:   auth.Token{AccessToken: "supersecret-token", Method: auth.MethodMicrosoft},
	})
	provider := &fakeProvider{method: auth.MethodMicrosoft}
	opts.AuthProvider = provider
	bus := event.NewBus()
	sink := subscribeSink(bus)
	s := NewSession(opts, bus)
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	res := s.Wait()
	if res.State != StateExited || res.ExitCode != 0 {
		t.Fatalf("result = %+v", res)
	}
	data, err := os.ReadFile(res.LogPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "supersecret-token") {
		t.Fatalf("日志泄露令牌: %s", data)
	}
	if !strings.Contains(string(data), "***") {
		t.Fatalf("日志未替换令牌: %s", data)
	}
	outputs, _ := sink.snapshot()
	for _, o := range outputs {
		if strings.Contains(o.Line, "supersecret-token") {
			t.Fatalf("事件泄露令牌: %+v", o)
		}
	}
}

func TestSessionRefreshesExpiredToken(t *testing.T) {
	script := fakeJavaScriptFile(t, "echo \"[12:00:00] [main/INFO]: args $*\"")
	oldID := auth.Identity{
		Account: auth.Account{Username: "OldName", Method: auth.MethodMicrosoft},
		Token:   auth.Token{AccessToken: "old-token", Method: auth.MethodMicrosoft},
	}
	newID := auth.Identity{
		Account: auth.Account{Username: "Alex", UUID: "01234567-89ab-cdef-0123-456789abcdef", Method: auth.MethodMicrosoft},
		Token:   auth.Token{AccessToken: "new-token", Method: auth.MethodMicrosoft},
	}
	provider := &fakeProvider{method: auth.MethodMicrosoft, validateErr: auth.ErrTokenExpired, refreshIdentity: newID}
	opts := sessionOptions(t, script, oldID)
	opts.AuthProvider = provider
	bus := event.NewBus()
	sink := subscribeSink(bus)
	s := NewSession(opts, bus)
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	res := s.Wait()
	if res.State != StateExited {
		t.Fatalf("result = %+v", res)
	}
	if provider.validateCalls != 1 || provider.refreshCalls != 1 {
		t.Fatalf("validate=%d refresh=%d", provider.validateCalls, provider.refreshCalls)
	}
	data, err := os.ReadFile(res.LogPath)
	if err != nil {
		t.Fatal(err)
	}
	logText := string(data)
	if strings.Contains(logText, "new-token") || strings.Contains(logText, "old-token") {
		t.Fatalf("日志泄露令牌: %s", logText)
	}
	if !strings.Contains(logText, "Alex") || !strings.Contains(logText, "***") {
		t.Fatalf("应使用刷新后的身份: %s", logText)
	}
	_, exits := sink.snapshot()
	if len(exits) != 1 || exits[0].RefreshedIdentity == nil || exits[0].RefreshedIdentity.Token.AccessToken != "new-token" {
		t.Fatalf("exits = %+v", exits)
	}
}

func TestSessionFailsWithoutSilentOfflineFallback(t *testing.T) {
	script := fakeJavaScriptFile(t, "echo '[12:00:00] [main/INFO]: should not run'")
	provider := &fakeProvider{
		method:      auth.MethodMicrosoft,
		validateErr: auth.ErrTokenExpired,
		refreshErr:  errors.New("refresh endpoint down"),
	}
	opts := sessionOptions(t, script, auth.Identity{
		Account: auth.Account{Username: "Steve", Method: auth.MethodMicrosoft},
		Token:   auth.Token{AccessToken: "expired", Method: auth.MethodMicrosoft},
	})
	opts.AuthProvider = provider
	bus := event.NewBus()
	sink := subscribeSink(bus)
	s := NewSession(opts, bus)
	err := s.Start(context.Background())
	if !errors.Is(err, ErrInvalidAuth) {
		t.Fatalf("err = %v, want ErrInvalidAuth", err)
	}
	if s.State() != StateIdle {
		t.Fatalf("State = %q, want idle", s.State())
	}
	if provider.refreshCalls != 1 {
		t.Fatalf("refreshCalls = %d", provider.refreshCalls)
	}
	_, exits := sink.snapshot()
	if len(exits) != 0 {
		t.Fatalf("启动前失败不应发布 launch.exit: %+v", exits)
	}
	if entries, err := os.ReadDir(opts.LogDir); err == nil {
		for _, e := range entries {
			t.Fatalf("启动前失败不应残留日志文件: %s", e.Name())
		}
	}
}

func TestSessionOutputSerialized(t *testing.T) {
	script := fakeJavaScriptFile(t, "i=0\nwhile [ $i -lt 100 ]; do\n  echo \"[12:00:00] [main/INFO]: line $i\"\n  i=$((i+1))\ndone")
	opts := sessionOptions(t, script, offlineIdentity(t))
	opts.AuthProvider = auth.NewOfflineProvider()
	bus := event.NewBus()
	sink := subscribeSink(bus)
	s := NewSession(opts, bus)
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	res := s.Wait()
	if res.State != StateExited {
		t.Fatalf("result = %+v", res)
	}
	outputs, _ := sink.snapshot()
	if len(outputs) != 100 {
		t.Fatalf("outputs = %d, state=%s exit=%d", len(outputs), res.State, res.ExitCode)
	}
	for i, o := range outputs {
		if o.Seq != i+1 {
			t.Fatalf("outputs[%d].Seq = %d", i, o.Seq)
		}
	}
	if sink.reentered.Load() {
		t.Fatal("输出回调发生并发重入")
	}
}

func TestSessionCancelledKillsProcess(t *testing.T) {
	script := fakeJavaScriptFile(t, "echo '[12:00:00] [main/INFO]: started'\nexec sleep 5")
	opts := sessionOptions(t, script, offlineIdentity(t))
	opts.AuthProvider = auth.NewOfflineProvider()
	bus := event.NewBus()
	s := NewSession(opts, bus)
	start := time.Now()
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	// 等进程真正跑起来再取消；不依赖输出事件（解析器会暂存最后一条日志等续行）。
	time.Sleep(200 * time.Millisecond)
	if err := s.Cancel(); err != nil {
		t.Fatal(err)
	}
	res := s.Wait()
	if res.State != StateCancelled {
		t.Fatalf("State = %q, want cancelled", res.State)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("取消后进程未及时结束: %v", elapsed)
	}
}

func TestSessionGPUUnsupportedBlocksStart(t *testing.T) {
	script := fakeJavaScriptFile(t, "touch started.marker")
	opts := sessionOptions(t, script, offlineIdentity(t))
	opts.AuthProvider = auth.NewOfflineProvider()
	opts.GPU = &fakeGPU{err: platform.ErrUnsupported}
	opts.GPUPreference = platform.GPUHighPerf
	bus := event.NewBus()
	sink := subscribeSink(bus)
	s := NewSession(opts, bus)
	err := s.Start(context.Background())
	if !errors.Is(err, platform.ErrUnsupported) {
		t.Fatalf("err = %v, want ErrUnsupported", err)
	}
	if s.State() != StateIdle {
		t.Fatalf("State = %q", s.State())
	}
	if _, err := os.Stat(filepath.Join(opts.GameDir, "started.marker")); !os.IsNotExist(err) {
		t.Fatal("GPU 偏好失败时进程不应启动")
	}
	_, exits := sink.snapshot()
	if len(exits) != 0 {
		t.Fatalf("不应发布 launch.exit: %+v", exits)
	}
}
