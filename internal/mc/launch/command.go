package launch

import (
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/NoelOrin/kusa/internal/mc/auth"
	"github.com/NoelOrin/kusa/internal/mc/version"
	"github.com/NoelOrin/kusa/internal/platform"
)

// Options 是一次启动所需的全部输入。
type Options struct {
	// JavaPath 是选中的 java 可执行文件。
	JavaPath string
	// Manifest 是已合并的完整版本清单。
	Manifest version.Manifest
	// Classpath 是完整 classpath，已包含客户端 jar 与全部库。
	Classpath string
	// NativesDirectory 是 native 解压目录。
	NativesDirectory string
	// Vars 是占位符取值。
	Vars Vars
	// MemoryMB 是最大堆大小；0 表示不加 -Xmx。
	MemoryMB int
	// MemoryInitialMB 是初始堆大小（-Xms）；0 表示不指定。
	MemoryInitialMB int
	// LockMemory 表示锁定内存分配（-Xms 等于 -Xmx）。
	LockMemory bool
	// IPStack 是 IP 协议偏好：default/ipv4/ipv6。
	IPStack string
	// ExtraJVM 是追加在清单参数之后的 JVM 参数。
	ExtraJVM []string
	// ExtraGame 是追加在清单参数之后的游戏参数。
	ExtraGame []string
	// WindowWidth 与 WindowHeight 是游戏窗口尺寸；0 表示使用游戏默认。
	WindowWidth  int
	WindowHeight int
	// Fullscreen 表示以全屏启动。
	Fullscreen bool
	// AutoJoinServer 是启动后自动进入的服务器地址 host[:port]；空表示不自动进入。
	AutoJoinServer string
	// Env 描述规则求值环境；空则按当前进程推断。
	Env *version.Environment
	// Auth 是要注入启动参数的身份快照。
	Auth auth.Identity
	// AuthProvider 用于校验与刷新 Auth 令牌；离线身份可为空。
	AuthProvider auth.Provider
	// GPUPreference 是该实例的 GPU 偏好。
	GPUPreference platform.GPUPref
	// GPU 是平台 GPU 偏好能力；GPUPreference 为 GPUAuto 时不调用。
	GPU platform.GPUPreference
	// GameDir 是进程工作目录。
	GameDir string
	// LogDir 是会话日志目录；空表示不落盘。
	LogDir string
	// SessionID 是会话标识；空时由 NewSession 生成。
	SessionID string
	// Log 是可选的结构化日志器。
	Log *slog.Logger
}

// Command 是可执行命令：程序路径与参数分开，交给 exec 而不是拼成字符串。
type Command struct {
	Path string
	Args []string
}

// Build 拼出启动命令。
func Build(opts Options) (Command, error) {
	if opts.JavaPath == "" {
		return Command{}, fmt.Errorf("launch: 缺少 Java 路径")
	}
	if opts.Manifest.MainClass == "" {
		return Command{}, fmt.Errorf("launch: 版本清单缺少 mainClass")
	}
	if opts.Classpath == "" {
		return Command{}, fmt.Errorf("launch: classpath 为空")
	}

	env := environment(opts)
	vars := opts.Vars.withDefaults(opts)
	if opts.Auth.Account.Username != "" || opts.Auth.Token.AccessToken != "" {
		player, uuid, accessToken, xuid, userType, clientID, authSession := opts.Auth.TokenFields()
		vars.AuthPlayerName = player
		vars.AuthUUID = uuid
		vars.AuthAccessToken = accessToken
		vars.AuthXUID = xuid
		vars.AuthUserType = userType
		vars.ClientID = clientID
		vars.AuthSession = authSession
	}
	vars.Classpath = opts.Classpath
	vars.NativesDirectory = opts.NativesDirectory

	args := make([]string, 0, 32)
	if opts.MemoryMB > 0 {
		initial := opts.MemoryInitialMB
		if opts.LockMemory || initial > opts.MemoryMB {
			initial = opts.MemoryMB
		}
		if initial > 0 {
			args = append(args, fmt.Sprintf("-Xms%dM", initial))
		}
		args = append(args, fmt.Sprintf("-Xmx%dM", opts.MemoryMB))
	}
	switch opts.IPStack {
	case "ipv4":
		args = append(args, "-Djava.net.preferIPv4Stack=true")
	case "ipv6":
		args = append(args, "-Djava.net.preferIPv6Addresses=true")
	}
	// 1.13 之前没有 arguments 字段，整段为 nil。
	if opts.Manifest.Arguments != nil {
		args = append(args, resolve(opts.Manifest.Arguments.JVM, env, vars)...)
	}
	args = append(args, opts.ExtraJVM...)
	args = append(args, vars.resolveUserProperties()...)
	args = append(args, "-cp", vars.Classpath, opts.Manifest.MainClass)
	if opts.Manifest.Arguments != nil {
		args = append(args, resolve(opts.Manifest.Arguments.Game, env, vars)...)
	}

	// 旧格式版本没有 arguments.game，参数在 minecraftArguments 里空格分隔。
	if opts.Manifest.Arguments == nil && opts.Manifest.LegacyArguments != "" {
		for _, raw := range strings.Fields(opts.Manifest.LegacyArguments) {
			args = append(args, expand(raw, vars))
		}
	}
	if opts.WindowWidth > 0 && opts.WindowHeight > 0 {
		args = append(args, "--width", strconv.Itoa(opts.WindowWidth), "--height", strconv.Itoa(opts.WindowHeight))
	}
	if opts.Fullscreen {
		args = append(args, "--fullscreen")
	}
	// 自动进服参数放在额外游戏参数之前，保持 ExtraGame 最后覆盖的语义。
	if opts.AutoJoinServer != "" {
		gameVersion := opts.Manifest.GameVersion
		if gameVersion == "" {
			gameVersion = opts.Manifest.ID
		}
		joinArgs, err := autoJoinArgs(opts.AutoJoinServer, gameVersion)
		if err != nil {
			return Command{}, err
		}
		args = append(args, joinArgs...)
	}
	args = append(args, opts.ExtraGame...)

	return Command{Path: opts.JavaPath, Args: args}, nil
}

// resolve 按规则过滤参数项并展开变量。
func resolve(items []version.Argument, env version.Environment, vars Vars) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if !version.Allowed(item.Rules, env) {
			continue
		}
		for _, s := range item.Strings() {
			out = append(out, expand(s, vars))
		}
	}
	return out
}

// environment 返回规则求值环境。
func environment(opts Options) version.Environment {
	if opts.Env != nil {
		return *opts.Env
	}
	return version.Environment{OS: runtime.GOOS, Arch: runtimeGOARCH()}
}

// runtimeGOARCH 把 Go 的 GOARCH 映射成清单里用的 arch 名。
func runtimeGOARCH() string {
	switch runtime.GOARCH {
	case "amd64":
		return "x64"
	case "arm64":
		return "arm64"
	case "386":
		return "x86"
	default:
		return runtime.GOARCH
	}
}

// withDefaults 补齐调用方未填的固定字段。
func (v Vars) withDefaults(opts Options) Vars {
	if v.LauncherName == "" {
		v.LauncherName = "kusa"
	}
	if v.ClasspathSep == "" {
		v.ClasspathSep = string(os.PathListSeparator)
	}
	if v.VersionName == "" {
		v.VersionName = opts.Manifest.ID
	}
	if v.GameDirectory == "" {
		v.GameDirectory = "."
	}
	return v
}

// resolveUserProperties 把 user_properties 占位符展开成单独参数。
//
// 清单里写的是 --userProperties ${user_properties}，值为 "{}" 时
// 游戏照常启动，这里只在有内容时补上。
func (v Vars) resolveUserProperties() []string {
	if v.UserProperties == "" {
		return nil
	}
	return []string{"--userProperties", v.UserProperties}
}
