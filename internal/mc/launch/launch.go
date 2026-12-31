package launch

import (
	"errors"
	"time"

	"github.com/NoelOrin/kusa/internal/mc/auth"
	"github.com/NoelOrin/kusa/internal/mc/launch/analysis"
)

var (
	// ErrSessionRunning 表示会话已在运行或正在启动。
	ErrSessionRunning = errors.New("launch: 会话已在运行")
	// ErrInvalidAuth 表示身份令牌无效或刷新失败。
	ErrInvalidAuth = errors.New("launch: 身份令牌无效或刷新失败")
	// ErrCrashed 表示游戏异常退出。
	ErrCrashed = errors.New("launch: 游戏异常退出")
)

// State 是会话生命周期状态。
type State string

const (
	// StateIdle 表示尚未启动。
	StateIdle State = "idle"
	// StateStarting 表示正在做启动前准备。
	StateStarting State = "starting"
	// StateRunning 表示游戏进程运行中。
	StateRunning State = "running"
	// StateExited 表示进程正常结束。
	StateExited State = "exited"
	// StateCrashed 表示进程异常退出且诊断出原因。
	StateCrashed State = "crashed"
	// StateCancelled 表示会话被取消。
	StateCancelled State = "cancelled"
)

// OutputEvent 是 launch.output 的只读快照。
type OutputEvent struct {
	// SessionID 是会话标识。
	SessionID string
	// Seq 是递增行号。
	Seq int
	// Line 是脱敏后的日志行。
	Line string
	// Level 是解析出的日志等级。
	Level analysis.Level
}

// ExitEvent 是 launch.exit 的只读快照。
type ExitEvent struct {
	// SessionID 是会话标识。
	SessionID string
	// State 是终态。
	State State
	// ExitCode 是进程退出码。
	ExitCode int
	// Cause 是崩溃原因诊断。
	Cause analysis.Cause
	// Evidence 是诊断证据。
	Evidence []string
	// LogPath 是会话日志路径；未落盘时为空。
	LogPath string
	// CrashReportPath 是本次会话新增的游戏崩溃报告路径；没有时为空。
	CrashReportPath string
	// Duration 是会话运行时长。
	Duration time.Duration
	// RefreshedIdentity 是令牌被刷新后的新身份，由 app 回写凭据存储。
	RefreshedIdentity *auth.Identity
}
