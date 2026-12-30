package link

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"testing"
	"time"
)

func TestPingModern(t *testing.T) {
	statusJSON := []byte(`{"version":{"name":"Paper 1.20.1","protocol":763},"players":{"max":20,"online":2,"sample":[{"name":"Alice"}]},"description":{"text":"Hello","color":"green"},"favicon":"data:image/png;base64,AAA"}`)
	respBody := appendVarInt(nil, 0)
	respBody = appendVarInt(respBody, int32(len(statusJSON)))
	respBody = append(respBody, statusJSON...)
	response := append(appendVarInt(nil, int32(len(respBody))), respBody...)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	serverDone := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			serverDone <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		br := bufio.NewReader(conn)
		length, err := readVarInt(br)
		if err != nil {
			serverDone <- err
			return
		}
		body := make([]byte, length)
		if _, err := io.ReadFull(br, body); err != nil {
			serverDone <- err
			return
		}
		r := bufio.NewReader(bytes.NewReader(body))
		packetID, err := readVarInt(r)
		if err != nil || packetID != 0 {
			serverDone <- errors.New("bad handshake id")
			return
		}
		protocol, err := readVarInt(r)
		if err != nil || protocol != pingProtocolVersion {
			serverDone <- errors.New("bad protocol")
			return
		}
		hostLen, err := readVarInt(r)
		if err != nil {
			serverDone <- err
			return
		}
		host := make([]byte, hostLen)
		if _, err := io.ReadFull(r, host); err != nil {
			serverDone <- err
			return
		}
		portBytes := make([]byte, 2)
		if _, err := io.ReadFull(r, portBytes); err != nil {
			serverDone <- err
			return
		}
		state, err := readVarInt(r)
		if err != nil || state != 1 {
			serverDone <- errors.New("bad state")
			return
		}
		statusLen, err := readVarInt(br)
		if err != nil || statusLen != 1 {
			serverDone <- errors.New("bad status request length")
			return
		}
		statusID, err := readVarInt(br)
		if err != nil || statusID != 0 {
			serverDone <- errors.New("bad status request")
			return
		}
		if _, err := conn.Write(response); err != nil {
			serverDone <- err
			return
		}
		serverDone <- nil
	}()

	addr := ln.Addr().String()
	host, portStr, _ := net.SplitHostPort(addr)
	_ = host
	st, err := Ping(context.Background(), addr, 2*time.Second)
	if err != nil {
		t.Fatalf("Ping error: %v", err)
	}
	if st.Version != "Paper 1.20.1" || st.Protocol != 763 || st.MOTD != "§aHello" {
		t.Fatalf("unexpected status: %+v", st)
	}
	if st.PlayersOnline != 2 || st.PlayersMax != 20 || len(st.PlayerSample) != 1 || st.PlayerSample[0] != "Alice" {
		t.Fatalf("players = %+v", st)
	}
	p, _ := strconv.Atoi(portStr)
	if int(st.Port) != p || st.Host == "" {
		t.Fatalf("host/port = %q:%d, want port %d", st.Host, st.Port, p)
	}
	if st.Latency <= 0 {
		t.Fatalf("latency = %v, want > 0", st.Latency)
	}
	if err := <-serverDone; err != nil {
		t.Fatalf("server: %v", err)
	}
}

func TestPingLegacyFallback(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	response := legacyPayload("1.5.2", 61, "Legacy MOTD", 5, 10)
	serverDone := make(chan error, 1)
	go func() {
		// 第一次连接模拟旧版服务器直接断开，触发回退。
		c1, err := ln.Accept()
		if err != nil {
			serverDone <- err
			return
		}
		_ = c1.SetDeadline(time.Now().Add(2 * time.Second))
		br := bufio.NewReader(c1)
		if length, err := readVarInt(br); err == nil {
			body := make([]byte, length)
			_, _ = io.ReadFull(br, body)
			_, _ = readVarInt(br)
			_, _ = readVarInt(br)
		}
		_ = c1.Close()
		// 第二次连接接收 0xFE 0x01 并返回旧版响应。
		c2, err := ln.Accept()
		if err != nil {
			serverDone <- err
			return
		}
		defer c2.Close()
		_ = c2.SetDeadline(time.Now().Add(2 * time.Second))
		buf := make([]byte, 2)
		if _, err := io.ReadFull(c2, buf); err != nil {
			serverDone <- err
			return
		}
		if buf[0] != 0xFE || buf[1] != 0x01 {
			serverDone <- errors.New("expected legacy probe")
			return
		}
		if _, err := c2.Write(response); err != nil {
			serverDone <- err
			return
		}
		serverDone <- nil
	}()

	st, err := Ping(context.Background(), ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("Ping legacy error: %v", err)
	}
	if st.Version != "1.5.2" || st.Protocol != 61 || st.MOTD != "Legacy MOTD" || st.PlayersOnline != 5 || st.PlayersMax != 10 {
		t.Fatalf("unexpected legacy status: %+v", st)
	}
	if err := <-serverDone; err != nil {
		t.Fatalf("server: %v", err)
	}
}

func TestPingTimeout(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	release := make(chan struct{})
	defer close(release)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		<-release
	}()

	st, err := Ping(context.Background(), ln.Addr().String(), 80*time.Millisecond)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("Ping timeout err = %v (status %+v), want ErrTimeout", err, st)
	}
}

func TestPingBadResponse(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		// 读取握手包后返回包 id=1 的非法状态包。
		br := bufio.NewReader(conn)
		length, err := readVarInt(br)
		if err != nil {
			return
		}
		body := make([]byte, length)
		if _, err := io.ReadFull(br, body); err != nil {
			return
		}
		_, _ = conn.Write([]byte{0x02, 0x01, 0x00})
	}()

	_, err = Ping(context.Background(), ln.Addr().String(), time.Second)
	if !errors.Is(err, ErrBadResponse) {
		t.Fatalf("Ping bad response err = %v, want ErrBadResponse", err)
	}
}

func TestPingCanceled(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	release := make(chan struct{})
	defer close(release)
	accepted := make(chan struct{})
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		close(accepted)
		defer conn.Close()
		<-release
	}()

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-accepted
		time.Sleep(30 * time.Millisecond)
		cancel()
	}()
	_, err = Ping(ctx, ln.Addr().String(), 5*time.Second)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Ping canceled err = %v, want context.Canceled", err)
	}
}
