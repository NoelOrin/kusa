package link

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// TunnelConfig 是启动 EasyTier 隧道所需的配置。
type TunnelConfig struct {
	// Binary 是 easytier-core 可执行文件路径。
	Binary string
	// Network 是网络名称。
	Network string
	// Key 是网络密钥，由调用方从 secrets/ 读取后传入。
	Key string
	// Relay 为 true 时开启中继模式。
	Relay bool
	// Port 是主机侧对外的 Minecraft 端口；0 表示不设置白名单与虚拟 IP。
	Port int
}

// TunnelStatus 是隧道运行态快照。
type TunnelStatus struct {
	// Running 表示隧道进程是否运行中。
	Running bool
	// Network 是当前已加入的网络名；未运行时为 network 字段记录的网络。
	Network string
	// Peers 是已知节点数。
	Peers int
	// Endpoint 是当前节点地址或端点描述。
	Endpoint string
}

// ErrTunnelAlreadyRunning 表示已有运行中的隧道，需先停止再加入其他网络。
var ErrTunnelAlreadyRunning = errors.New("link: 隧道已在运行")

// Tunnel 是联机隧道的启停与状态接口。
type Tunnel interface {
	// Start 按配置启动隧道。
	Start(ctx context.Context, cfg TunnelConfig) error
	// Stop 停止隧道。
	Stop(ctx context.Context) error
	// Status 返回当前运行态。
	Status(ctx context.Context) (TunnelStatus, error)
}

// ExternalTunnel 通过外部 EasyTier 二进制提供隧道能力。
type ExternalTunnel struct {
	// Starter 是 app 注入的脱离进程启动器。
	Starter DetachedStarter
	// StateFile 是运行态 JSON 的落盘路径，由 app 按 cache/ 约定传入。
	StateFile string
}

// tunnelState 是运行态文件的磁盘格式。
type tunnelState struct {
	Running  bool   `json:"running"`
	Network  string `json:"network,omitempty"`
	Peers    int    `json:"peers"`
	Endpoint string `json:"endpoint"`
	PID      int    `json:"pid"`
}

// tunnelMu 串行化 Start/Stop/Status 对状态文件的读写，避免并发重复拉起。
var tunnelMu sync.Mutex

// buildTunnelArgs 拼装 EasyTier 启动参数。
func buildTunnelArgs(cfg TunnelConfig) []string {
	args := []string{
		"--no-tun",
		"--network-name", cfg.Network,
		"--network-secret", cfg.Key,
		"--relay-network-whitelist", cfg.Network,
		"--private-mode", "true",
	}
	if cfg.Relay {
		args = append(args, "--relay")
	}
	if cfg.Port > 0 {
		port := strconv.Itoa(cfg.Port)
		args = append(args, "-i", "10.114.51.41", "--tcp-whitelist", port, "--udp-whitelist", port)
	}
	return args
}

// Start 校验配置并拉起 EasyTier 进程，随后写入运行态文件。
func (t *ExternalTunnel) Start(ctx context.Context, cfg TunnelConfig) error {
	tunnelMu.Lock()
	defer tunnelMu.Unlock()
	if t.Starter == nil {
		return fmt.Errorf("link: 未注入 DetachedStarter")
	}
	if cfg.Binary == "" {
		return fmt.Errorf("%w: 未指定可执行文件路径", ErrBinaryNotFound)
	}
	info, err := os.Stat(cfg.Binary)
	if err != nil || info.IsDir() {
		return fmt.Errorf("%w: %s", ErrBinaryNotFound, cfg.Binary)
	}
	if strings.TrimSpace(cfg.Network) == "" {
		return fmt.Errorf("link: 隧道网络名不能为空")
	}
	if cfg.Key == "" {
		return fmt.Errorf("link: 隧道密钥不能为空")
	}
	if cfg.Port < 0 || cfg.Port > 65535 {
		return fmt.Errorf("link: 隧道端口超出范围: %d", cfg.Port)
	}
	if st, err := t.readState(); err == nil && st.Running {
		return fmt.Errorf("%w: %s", ErrTunnelAlreadyRunning, st.Network)
	}

	args := buildTunnelArgs(cfg)
	env := append(os.Environ(), "EASYTIER_NETWORK_SECRET="+cfg.Key)
	pid := 0
	if ps, ok := t.Starter.(ProcessStarter); ok {
		pid, err = ps.StartProcess(ctx, cfg.Binary, args, env)
	} else {
		err = t.Starter.Start(ctx, cfg.Binary, args, env)
	}
	if err != nil {
		return fmt.Errorf("link: 启动 EasyTier 失败: %w", err)
	}
	return t.writeState(tunnelState{Running: true, Network: strings.TrimSpace(cfg.Network), PID: pid})
}

// Stop 通过注入的进程清理接口结束隧道进程并重置运行态文件。
//
// 状态文件不存在或已停止时重复调用返回 nil。
func (t *ExternalTunnel) Stop(ctx context.Context) error {
	tunnelMu.Lock()
	defer tunnelMu.Unlock()
	st, err := t.readState()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if !st.Running {
		return nil
	}
	stopper, ok := t.Starter.(ProcessStopper)
	if !ok {
		return fmt.Errorf("%w: 注入的启动器不支持停止进程", ErrUnsupported)
	}
	if err := stopper.StopProcess(ctx, st.PID); err != nil {
		return fmt.Errorf("link: 停止 EasyTier 失败: %w", err)
	}
	return t.writeState(tunnelState{})
}

// Status 读取运行态文件并返回快照；从未启动过（无状态文件）时返回未运行的空快照。
func (t *ExternalTunnel) Status(ctx context.Context) (TunnelStatus, error) {
	tunnelMu.Lock()
	defer tunnelMu.Unlock()
	st, err := t.readState()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return TunnelStatus{}, nil
		}
		return TunnelStatus{}, err
	}
	return TunnelStatus{Running: st.Running, Network: st.Network, Peers: st.Peers, Endpoint: st.Endpoint}, nil
}

// statePath 返回运行态文件绝对路径，未配置时返回错误。
func (t *ExternalTunnel) statePath() (string, error) {
	if strings.TrimSpace(t.StateFile) == "" {
		return "", fmt.Errorf("link: 未配置隧道状态文件")
	}
	return t.StateFile, nil
}

// readState 读取运行态文件；文件不存在时返回 os.ErrNotExist。
func (t *ExternalTunnel) readState() (tunnelState, error) {
	path, err := t.statePath()
	if err != nil {
		return tunnelState{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return tunnelState{}, fmt.Errorf("link: 读取隧道状态文件失败: %w", err)
	}
	var st tunnelState
	if err := json.Unmarshal(data, &st); err != nil {
		return tunnelState{}, fmt.Errorf("link: 解析隧道状态文件失败: %w", err)
	}
	return st, nil
}

// writeState 原子写入运行态文件。
func (t *ExternalTunnel) writeState(st tunnelState) error {
	path, err := t.statePath()
	if err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("link: 创建隧道状态目录失败: %w", err)
		}
	}
	data, err := json.Marshal(st)
	if err != nil {
		return fmt.Errorf("link: 编码隧道状态失败: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".easytier-state-*")
	if err != nil {
		return fmt.Errorf("link: 创建隧道状态临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return fmt.Errorf("link: 写入隧道状态失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("link: 关闭隧道状态文件失败: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("link: 提交隧道状态文件失败: %w", err)
	}
	return nil
}
