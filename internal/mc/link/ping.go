package link

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"syscall"
	"time"
)

const (
	// pingProtocolVersion 是握手包声明的协议号。
	pingProtocolVersion = 772
	// maxStatusPayload 是状态响应 JSON 的长度上限。
	maxStatusPayload = 2 << 20
	// defaultPingTimeout 是未指定超时时间时的默认值。
	defaultPingTimeout = 10 * time.Second
)

// Ping 查询服务器状态，支持 1.7+ 状态协议并在 EOF 或 0xFF 踢出包时回退到 1.6 旧版探测。
//
// 超时返回包装 ErrTimeout 的错误；ctx 取消立即关闭连接并返回 ctx.Err()。
func Ping(ctx context.Context, addr string, timeout time.Duration) (Status, error) {
	host, port, err := ValidateAddr(addr)
	if err != nil {
		return Status{}, err
	}
	if timeout <= 0 {
		timeout = defaultPingTimeout
	}
	pctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	conn, err := dialPing(pctx, ctx, host, port)
	if err != nil {
		return Status{}, err
	}
	stopClose := context.AfterFunc(pctx, func() { _ = conn.Close() })
	st, legacy, err := modernPing(conn, host, port)
	stopClose()
	conn.Close()
	if err == nil {
		st.Host = host
		st.Port = port
		st.Latency = time.Since(start)
		return st, nil
	}
	if !legacy {
		return Status{}, classifyPingError(ctx, pctx, err)
	}

	lconn, err := dialPing(pctx, ctx, host, port)
	if err != nil {
		return Status{}, err
	}
	stopLegacyClose := context.AfterFunc(pctx, func() { _ = lconn.Close() })
	defer stopLegacyClose()
	defer lconn.Close()
	if deadline, ok := pctx.Deadline(); ok {
		_ = lconn.SetDeadline(deadline)
	}
	if _, err := lconn.Write([]byte{0xFE, 0x01}); err != nil {
		return Status{}, classifyPingError(ctx, pctx, err)
	}
	data, err := io.ReadAll(lconn)
	if err != nil {
		return Status{}, classifyPingError(ctx, pctx, err)
	}
	st, err = ParseLegacyStatus(data)
	if err != nil {
		return Status{}, fmt.Errorf("%w: %w", ErrBadResponse, err)
	}
	st.Host = host
	st.Port = port
	st.Latency = time.Since(start)
	return st, nil
}

// dialPing 建立 TCP 连接，并把超时、取消与普通连接失败区分为对应错误。
func dialPing(pctx, ctx context.Context, host string, port uint16) (net.Conn, error) {
	var d net.Dialer
	conn, err := d.DialContext(pctx, "tcp", net.JoinHostPort(host, strconv.Itoa(int(port))))
	if err == nil {
		if deadline, ok := pctx.Deadline(); ok {
			_ = conn.SetDeadline(deadline)
		}
		return conn, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if errors.Is(pctx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("%w: 连接 %s:%d 超时", ErrTimeout, host, port)
	}
	return nil, fmt.Errorf("link: 连接服务器 %s:%d 失败: %w", host, port, err)
}

// classifyPingError 把读写错误归一为超时、取消或坏响应。
func classifyPingError(ctx, pctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(pctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%w: %w", ErrTimeout, err)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("%w: %w", ErrTimeout, err)
	}
	if errors.Is(err, ErrBadResponse) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrBadResponse, err)
}

// modernPing 执行 1.7+ 握手与状态查询；第二个返回值表示是否应回退旧版探测。
func modernPing(conn net.Conn, host string, port uint16) (Status, bool, error) {
	if _, err := conn.Write(buildHandshake(host, port)); err != nil {
		return Status{}, shouldTryLegacy(err), err
	}
	if _, err := conn.Write([]byte{0x01, 0x00}); err != nil {
		return Status{}, shouldTryLegacy(err), err
	}

	br := bufio.NewReader(conn)
	first, err := br.ReadByte()
	if err != nil {
		return Status{}, shouldTryLegacy(err), err
	}
	if first == 0xFF {
		// 0xFF 既可能是旧版踢出包，也可能是较长状态包的长度 VarInt 首字节；
		// 先按现代协议尝试解析，失败再回退。
		if st, err := readStatusResponse(br, first); err == nil {
			return st, false, nil
		}
		return Status{}, true, fmt.Errorf("%w: 服务器返回 0xFF 响应", ErrBadResponse)
	}
	st, err := readStatusResponse(br, first)
	if err != nil {
		return Status{}, shouldTryLegacy(err), err
	}
	return st, false, nil
}

// shouldTryLegacy 判断现代协议读写失败是否应视为旧版服务器而回退探测。
func shouldTryLegacy(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE)
}

// readStatusResponse 读取一个长度前缀包并解析状态 JSON。
func readStatusResponse(r *bufio.Reader, first byte) (Status, error) {
	length, err := readVarIntWithFirst(r, first)
	if err != nil {
		return Status{}, err
	}
	if length <= 0 || length > maxStatusPayload {
		return Status{}, fmt.Errorf("%w: 状态包长度 %d 无效", ErrBadResponse, length)
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(r, body); err != nil {
		return Status{}, err
	}
	packetID, err := readVarInt(bytes.NewReader(body))
	if err != nil {
		return Status{}, fmt.Errorf("%w: 读取包 id 失败: %w", ErrBadResponse, err)
	}
	if packetID == 255 {
		return Status{}, fmt.Errorf("%w: 服务器返回踢出包", ErrBadResponse)
	}
	if packetID != 0 {
		return Status{}, fmt.Errorf("%w: 意外的包 id %d", ErrBadResponse, packetID)
	}
	rest := bytes.NewReader(body)
	if _, err := readVarInt(rest); err != nil {
		return Status{}, fmt.Errorf("%w: 读取状态包 id 失败: %w", ErrBadResponse, err)
	}
	jsonLen, err := readVarInt(rest)
	if err != nil {
		return Status{}, fmt.Errorf("%w: 读取状态字符串长度失败: %w", ErrBadResponse, err)
	}
	if jsonLen < 0 || jsonLen > maxStatusPayload {
		return Status{}, fmt.Errorf("%w: 状态 JSON 长度 %d 无效", ErrBadResponse, jsonLen)
	}
	payload := make([]byte, jsonLen)
	if _, err := io.ReadFull(rest, payload); err != nil {
		return Status{}, fmt.Errorf("%w: 状态 JSON 不完整: %w", ErrBadResponse, err)
	}
	return ParseStatus(payload)
}

// buildHandshake 构造 1.7+ 握手包与状态请求（状态 1）。
func buildHandshake(host string, port uint16) []byte {
	var body bytes.Buffer
	body.Write(appendVarInt(nil, 0))
	body.Write(appendVarInt(nil, pingProtocolVersion))
	body.Write(appendVarInt(nil, int32(len(host))))
	body.WriteString(host)
	body.WriteByte(byte(port >> 8))
	body.WriteByte(byte(port))
	body.Write(appendVarInt(nil, 1))

	out := appendVarInt(nil, int32(body.Len()))
	out = append(out, body.Bytes()...)
	return out
}

// appendVarInt 把整数按 Minecraft VarInt 规则追加到 buf。
func appendVarInt(buf []byte, value int32) []byte {
	v := uint32(value)
	for {
		if v&^0x7F == 0 {
			return append(buf, byte(v))
		}
		buf = append(buf, byte(v&0x7F|0x80))
		v >>= 7
	}
}

// readVarInt 从流中读取 VarInt。
func readVarInt(r io.ByteReader) (int32, error) {
	first, err := r.ReadByte()
	if err != nil {
		return 0, err
	}
	return readVarIntWithFirst(r, first)
}

// readVarIntWithFirst 从已读取的首字节继续读取 VarInt。
func readVarIntWithFirst(r io.ByteReader, first byte) (int32, error) {
	var result uint32
	b := first
	for i := 0; ; i++ {
		result |= uint32(b&0x7F) << (7 * i)
		if b&0x80 == 0 {
			return int32(result), nil
		}
		if i == 4 {
			return 0, fmt.Errorf("%w: VarInt 过长", ErrBadResponse)
		}
		next, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		b = next
	}
}
