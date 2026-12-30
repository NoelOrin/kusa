package link

import (
	"context"
	"fmt"
)

// RoomInfo 是房间的只读描述。
type RoomInfo struct {
	// Code 是房间编号。
	Code string
	// Name 是房间名称。
	Name string
	// Host 是房主名称。
	Host string
	// Players 是当前玩家数。
	Players int
	// Protocol 是房间协议版本或协议号。
	Protocol int
}

// PeerInfo 是房间内一个节点的描述。
type PeerInfo struct {
	// ID 是节点标识。
	ID string
	// Name 是节点名称。
	Name string
	// LatencyMS 是到该节点的延迟（毫秒）。
	LatencyMS int64
}

// RoomClient 是 Scaffolding 房间服务的接口；完整大厅与玩家同步不在 L1 范围内。
type RoomClient interface {
	// Join 加入房间。
	Join(ctx context.Context, code string) (RoomInfo, error)
	// Leave 离开房间。
	Leave(ctx context.Context) error
	// Peers 返回房间内节点列表。
	Peers(ctx context.Context) ([]PeerInfo, error)
}

// UnsupportedRoomClient 是 L1 的占位实现，所有操作明确返回 ErrUnsupported。
type UnsupportedRoomClient struct{}

// Join 返回 ErrUnsupported。
func (UnsupportedRoomClient) Join(ctx context.Context, code string) (RoomInfo, error) {
	return RoomInfo{}, fmt.Errorf("%w: 房间服务尚未接入", ErrUnsupported)
}

// Leave 返回 ErrUnsupported。
func (UnsupportedRoomClient) Leave(ctx context.Context) error {
	return fmt.Errorf("%w: 房间服务尚未接入", ErrUnsupported)
}

// Peers 返回 ErrUnsupported。
func (UnsupportedRoomClient) Peers(ctx context.Context) ([]PeerInfo, error) {
	return nil, fmt.Errorf("%w: 房间服务尚未接入", ErrUnsupported)
}
