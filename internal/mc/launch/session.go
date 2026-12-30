package launch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/mc/auth"
	"github.com/NoelOrin/kusa/internal/mc/launch/analysis"
)

// Result 是一次会话结束后的结果快照。
type Result struct {
	// State 是终态。
	State State
	// ExitCode 是进程退出码。
	ExitCode int
	// Diagnosis 是崩溃诊断结果。
	Diagnosis analysis.Diagnosis
	// LogPath 是会话日志路径；未落盘时为空。
	LogPath string
}

// Session 管理一次游戏启动的生命周期：令牌校验/刷新、GPU 偏好、命令准备、
// 进程启动、日志脱敏落盘、事件发布与崩溃诊断。
type Session struct {
	opts Options
	bus  *event.Bus

	mu        sync.Mutex
	state     State
	result    Result
	proc      *Process
	cancel    context.CancelFunc
	ctx       context.Context
	started   chan struct{}
	startTime time.Time
	logFile   *os.File
	logPath   string
	refreshed *auth.Identity
	baseline  map[string]bool
	done      chan struct{}
	waitOnce  sync.Once

	// 以下字段只在进程输出回调串行执行期间访问，Wait 在输出结束后读取。
	parser *analysis.Parser
	seq    int
	lines  []analysis.Line
	token  string
}

// NewSession 创建但尚未启动的会话。
func NewSession(opts Options, bus *event.Bus) *Session {
	if opts.SessionID == "" {
		opts.SessionID = fmt.Sprintf("session-%d", time.Now().UnixNano())
	}
	return &Session{
		opts:   opts,
		bus:    bus,
		state:  StateIdle,
		parser: &analysis.Parser{},
	}
}

// Start 做启动前准备并启动游戏进程。
//
// 启动前失败不会发布 launch.exit，状态回到 StateIdle；令牌刷新失败不会静默降级。
func (s *Session) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.state != StateIdle {
		s.mu.Unlock()
		return fmt.Errorf("launch: %w", ErrSessionRunning)
	}
	s.state = StateStarting
	s.started = make(chan struct{})
	s.done = make(chan struct{})
	s.mu.Unlock()

	sessionCtx, cancel := context.WithCancel(ctx)
	fail := func(err error) error {
		s.mu.Lock()
		s.cancel = nil
		lf := s.logFile
		s.logFile = nil
		logPath := s.logPath
		s.logPath = ""
		started := s.started
		done := s.done
		s.started = nil
		s.done = nil
		s.proc = nil
		s.ctx = nil
		s.state = StateIdle
		s.mu.Unlock()

		cancel()
		if lf != nil {
			_ = lf.Close()
		}
		if logPath != "" {
			_ = os.Remove(logPath)
		}
		if started != nil {
			close(started)
		}
		if done != nil {
			close(done)
		}
		return err
	}

	s.mu.Lock()
	s.cancel = cancel
	s.ctx = sessionCtx
	s.mu.Unlock()

	opts := s.opts
	if opts.LogDir != "" {
		if err := os.MkdirAll(opts.LogDir, 0o755); err != nil {
			return fail(fmt.Errorf("launch: 创建日志目录 %s 失败: %w", opts.LogDir, err))
		}
		logPath := filepath.Join(opts.LogDir, sessionFileName(opts.SessionID)+".log")
		lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return fail(fmt.Errorf("launch: 打开会话日志 %s 失败: %w", logPath, err))
		}
		s.mu.Lock()
		s.logFile = lf
		s.logPath = logPath
		s.mu.Unlock()
	}

	id := opts.Auth
	var refreshed *auth.Identity
	if opts.AuthProvider != nil {
		if err := auth.Validate(sessionCtx, opts.AuthProvider, id.Token); err != nil {
			if !errors.Is(err, auth.ErrTokenExpired) {
				return fail(fmt.Errorf("launch: %w: 令牌校验失败: %w", ErrInvalidAuth, err))
			}
			newID, rerr := auth.Refresh(sessionCtx, opts.AuthProvider, id.Token)
			if rerr != nil {
				return fail(fmt.Errorf("launch: %w: 刷新令牌失败: %w", ErrInvalidAuth, rerr))
			}
			id = newID
			copied := newID
			refreshed = &copied
		}
	} else if id.Token.Method != auth.MethodOffline && id.Token.AccessToken != "" && id.Token.AccessToken != "0" {
		return fail(fmt.Errorf("launch: %w: 非离线身份缺少认证提供者", ErrInvalidAuth))
	}
	opts.Auth = id

	cmd, err := Build(opts)
	if err != nil {
		return fail(err)
	}
	env, err := ApplyGPU(sessionCtx, opts.GPU, opts.GPUPreference, os.Environ())
	if err != nil {
		return fail(err)
	}
	baseline := snapshotCrashReports(opts.GameDir)

	s.mu.Lock()
	s.token = id.Token.AccessToken
	s.startTime = time.Now()
	s.baseline = baseline
	s.refreshed = refreshed
	s.opts.Auth = id
	s.mu.Unlock()

	proc, err := Start(sessionCtx, cmd, opts.GameDir, env, s.onLine)
	if err != nil {
		return fail(fmt.Errorf("launch: 启动游戏进程失败: %w", err))
	}

	s.mu.Lock()
	s.proc = proc
	s.state = StateRunning
	started := s.started
	s.mu.Unlock()
	if started != nil {
		close(started)
	}
	return nil
}

// onLine 由 Process 串行调用，处理一行原始输出。
func (s *Session) onLine(raw string) {
	scrubbed := analysis.Scrub(raw, s.token)
	if s.logFile != nil {
		_, _ = s.logFile.WriteString(scrubbed + "\n")
	}
	for _, ln := range s.parser.Feed(scrubbed) {
		s.emit(ln)
	}
}

func (s *Session) emit(ln analysis.Line) {
	s.seq++
	s.lines = append(s.lines, ln)
	line := ln.Raw
	if line == "" {
		line = ln.Message
	}
	if s.bus != nil {
		s.bus.Publish(event.TopicLaunchOutput, OutputEvent{
			SessionID: s.opts.SessionID,
			Seq:       s.seq,
			Line:      line,
			Level:     ln.Level,
		})
	}
}

// Wait 等待进程结束，完成日志刷新、崩溃诊断并发布 launch.exit。
func (s *Session) Wait() Result {
	s.mu.Lock()
	if s.state == StateStarting && s.started != nil {
		started := s.started
		s.mu.Unlock()
		<-started
		s.mu.Lock()
	}
	proc := s.proc
	s.mu.Unlock()
	if proc == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.result
	}
	s.waitOnce.Do(func() { s.finish(proc) })
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.result
}

func (s *Session) finish(proc *Process) {
	s.mu.Lock()
	ctx := s.ctx
	logFile := s.logFile
	logPath := s.logPath
	startTime := s.startTime
	baseline := s.baseline
	refreshed := s.refreshed
	bus := s.bus
	opts := s.opts
	s.mu.Unlock()

	waitErr := proc.Wait()
	exitCode := 0
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}

	for _, ln := range s.parser.Finish() {
		s.emit(ln)
	}
	tail := crashReportTail(opts.GameDir, baseline)
	diag := analysis.Diagnose(s.lines, tail)

	state := StateExited
	switch {
	case exitCode == 0:
		state = StateExited
	case ctx != nil && ctx.Err() != nil:
		state = StateCancelled
	case diag.Cause != analysis.CauseUnknown:
		state = StateCrashed
	default:
		state = StateExited
	}

	if logFile != nil {
		_ = logFile.Close()
	}
	duration := time.Since(startTime)
	result := Result{
		State:     state,
		ExitCode:  exitCode,
		Diagnosis: diag,
		LogPath:   logPath,
	}
	var refreshedCopy *auth.Identity
	if refreshed != nil {
		copied := *refreshed
		refreshedCopy = &copied
	}
	evt := ExitEvent{
		SessionID:         opts.SessionID,
		State:             state,
		ExitCode:          exitCode,
		Cause:             diag.Cause,
		Evidence:          append([]string(nil), diag.Evidence...),
		LogPath:           logPath,
		Duration:          duration,
		RefreshedIdentity: refreshedCopy,
	}

	s.mu.Lock()
	s.logFile = nil
	s.result = result
	s.state = state
	done := s.done
	s.mu.Unlock()
	if bus != nil {
		bus.Publish(event.TopicLaunchExit, evt)
	}
	if done != nil {
		close(done)
	}
}

// Cancel 取消会话上下文，触发进程终止；Wait 仍会完成收尾并发布 launch.exit。
func (s *Session) Cancel() error {
	s.mu.Lock()
	state := s.state
	cancel := s.cancel
	s.mu.Unlock()
	if state != StateStarting && state != StateRunning {
		return nil
	}
	if cancel != nil {
		cancel()
	}
	return nil
}

// State 返回当前会话状态。
func (s *Session) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func sessionFileName(id string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|', 0:
			return '_'
		default:
			return r
		}
	}, id)
}
