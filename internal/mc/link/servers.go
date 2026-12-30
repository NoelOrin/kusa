package link

import (
	"context"
	"fmt"
	"strings"
)

// List 返回服务器列表。
func List(ctx context.Context, s ServerStore) ([]Server, error) {
	if s == nil {
		return nil, fmt.Errorf("link: 未注入 ServerStore")
	}
	servers, err := s.ListServers(ctx)
	if err != nil {
		return nil, fmt.Errorf("link: 读取服务器列表失败: %w", err)
	}
	return servers, nil
}

// Add 校验地址并保存一条服务器记录。
//
// 地址化为 host 与 port 分别存储；名称为空时使用主机名。
func Add(ctx context.Context, s ServerStore, name, addr string) (Server, error) {
	if s == nil {
		return Server{}, fmt.Errorf("link: 未注入 ServerStore")
	}
	host, port, err := ValidateAddr(addr)
	if err != nil {
		return Server{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = host
	}
	server := Server{Name: name, Addr: host, Port: port}
	if err := s.SaveServer(ctx, server); err != nil {
		return Server{}, fmt.Errorf("link: 保存服务器 %s 失败: %w", host, err)
	}
	return server, nil
}

// Remove 按 id 删除服务器记录。
func Remove(ctx context.Context, s ServerStore, id int64) error {
	if s == nil {
		return fmt.Errorf("link: 未注入 ServerStore")
	}
	if id <= 0 {
		return fmt.Errorf("link: 服务器 id 无效: %d", id)
	}
	if err := s.DeleteServer(ctx, id); err != nil {
		return fmt.Errorf("link: 删除服务器 %d 失败: %w", id, err)
	}
	return nil
}

// Update 按 id 修改服务器的名称与地址，保留最近一次延迟记录。
//
// 地址重新校验并规范化；名称留空时回落到主机名。记录不存在时报错。
func Update(ctx context.Context, s ServerStore, id int64, name, addr string) (Server, error) {
	if s == nil {
		return Server{}, fmt.Errorf("link: 未注入 ServerStore")
	}
	if id <= 0 {
		return Server{}, fmt.Errorf("link: 服务器 id 无效: %d", id)
	}
	host, port, err := ValidateAddr(addr)
	if err != nil {
		return Server{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = host
	}
	servers, err := s.ListServers(ctx)
	if err != nil {
		return Server{}, fmt.Errorf("link: 读取服务器列表失败: %w", err)
	}
	var current *Server
	for i := range servers {
		if servers[i].ID == id {
			current = &servers[i]
			break
		}
	}
	if current == nil {
		return Server{}, fmt.Errorf("link: 服务器 %d 不存在", id)
	}
	current.Name = name
	current.Addr = host
	current.Port = port
	if err := s.SaveServer(ctx, *current); err != nil {
		return Server{}, fmt.Errorf("link: 保存服务器 %s 失败: %w", host, err)
	}
	return *current, nil
}

// ApplyPing 把一次 Ping 结果合并进服务器记录：成功时更新延迟并清空错误，失败时只记录错误。
func ApplyPing(s Server, st Status, pingErr error) Server {
	if pingErr != nil {
		s.LastErr = pingErr.Error()
		return s
	}
	s.LastLatencyMS = st.Latency.Milliseconds()
	s.LastErr = ""
	return s
}
