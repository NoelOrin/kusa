package link

import (
	"encoding/binary"
	"fmt"
)

// maxFrameSize 是单帧负载的上限，防止恶意长度字段导致过量分配。
const maxFrameSize = 16 << 20

// EncodeFrame 把负载编码为「4 字节大端长度 + 负载」的帧。
func EncodeFrame(payload []byte) []byte {
	frame := make([]byte, 4+len(payload))
	binary.BigEndian.PutUint32(frame[:4], uint32(len(payload)))
	copy(frame[4:], payload)
	return frame
}

// DecodeFrame 解码一帧并返回负载副本；截断、超长或带多余尾随字节时返回 ErrBadResponse。
func DecodeFrame(data []byte) ([]byte, error) {
	if len(data) < 4 {
		return nil, fmt.Errorf("%w: 帧头不足 4 字节", ErrBadResponse)
	}
	n := binary.BigEndian.Uint32(data[:4])
	if n > maxFrameSize {
		return nil, fmt.Errorf("%w: 帧长度 %d 超过上限", ErrBadResponse, n)
	}
	if len(data) != 4+int(n) {
		return nil, fmt.Errorf("%w: 帧长度不匹配，声明 %d 实际 %d", ErrBadResponse, n, len(data)-4)
	}
	out := make([]byte, n)
	copy(out, data[4:])
	return out, nil
}
