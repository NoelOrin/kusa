// Package link 提供 Minecraft 服务器地址校验、状态查询、服务器列表与联机隧道的最小能力。
//
// 本包只依赖标准库：服务器持久化、进程脱离等外部能力由调用方通过窄接口注入，
// 以遵守分域契约的依赖白名单。
package link

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrTimeout 表示查询在超时时间内没有得到完整响应。
	ErrTimeout = errors.New("link: 查询超时")
	// ErrBadResponse 表示服务器响应不符合预期协议格式。
	ErrBadResponse = errors.New("link: 服务器响应格式无效")
	// ErrUnsupportedPing 表示服务器的 ping 协议不受支持。
	ErrUnsupportedPing = errors.New("link: 不支持的 ping 协议")
	// ErrBinaryNotFound 表示 EasyTier 可执行文件不存在。
	ErrBinaryNotFound = errors.New("link: EasyTier 可执行文件不存在")
	// ErrUnsupported 表示当前能力未接入或不支持。
	ErrUnsupported = errors.New("link: 当前不可用或不支持该能力")
)

// Server 是服务器列表中的一条记录。
type Server struct {
	// ID 是存储层分配的主键；新增时为 0。
	ID int64
	// Name 是用户可见名称。
	Name string
	// Addr 是主机名或 IP，不含端口。
	Addr string
	// Port 是服务器端口。
	Port uint16
	// LastLatencyMS 是上一次成功查询的延迟（毫秒）。
	LastLatencyMS int64
	// LastErr 是上一次查询失败的描述；成功查询后清空。
	LastErr string
}

// ModInfo 是服务器声明的一个模组。
type ModInfo struct {
	// ID 是模组标识。
	ID string
	// Version 是模组版本。
	Version string
}

// Status 是一次 McPing 的只读快照。
type Status struct {
	// Host 是查询使用的主机名或 IP。
	Host string
	// Version 是服务器版本名。
	Version string
	// MOTD 是解析后的消息文本（含 § 样式码）。
	MOTD string
	// Favicon 是服务器图标 data URL。
	Favicon string
	// Port 是查询使用的端口。
	Port uint16
	// Protocol 是服务器协议号。
	Protocol int
	// PlayersOnline 是当前在线人数。
	PlayersOnline int
	// PlayersMax 是最大人数。
	PlayersMax int
	// PlayerSample 是服务器给出的玩家名样本。
	PlayerSample []string
	// Mods 是服务器声明的模组列表。
	Mods []ModInfo
	// Latency 是查询往返耗时。
	Latency time.Duration
}

// ServerStore 由 app 绑定 internal/store 的服务器持久化能力。
type ServerStore interface {
	// ListServers 返回全部服务器记录。
	ListServers(ctx context.Context) ([]Server, error)
	// SaveServer 保存一条服务器记录；ID 为 0 时由存储层分配。
	SaveServer(ctx context.Context, s Server) error
	// DeleteServer 删除指定记录。
	DeleteServer(ctx context.Context, id int64) error
}

// DetachedStarter 由 app 绑定 platform.OS 的脱离进程启动能力。
type DetachedStarter interface {
	// Start 以脱离当前进程的方式启动可执行文件。
	Start(ctx context.Context, path string, args, env []string) error
}

// ProcessStarter 是 DetachedStarter 的可选扩展：启动并返回进程号，供运行态记录与停止使用。
type ProcessStarter interface {
	// StartProcess 启动进程并返回 PID。
	StartProcess(ctx context.Context, path string, args, env []string) (int, error)
}

// ProcessStopper 是 DetachedStarter 的可选扩展：结束由 Start 拉起的进程。
//
// pid 为 0 表示未记录进程号，由实现方按自身记录的启动信息清理。
type ProcessStopper interface {
	// StopProcess 结束指定进程。
	StopProcess(ctx context.Context, pid int) error
}
