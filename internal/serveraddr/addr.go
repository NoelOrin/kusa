// Package serveraddr 解析并校验 Minecraft 服务器地址 host[:port]。
//
// 配置、实例与服务器列表共用同一套地址规则，避免各包各写一份解析。
package serveraddr

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// DefaultPort 是省略端口时使用的 Minecraft 默认端口。
const DefaultPort uint16 = 25565

// Parse 解析并规范化服务器地址，返回不含端口的 host 与端口号。
//
// 支持域名、IPv4、方括号包裹的 IPv6；省略端口时默认 25565。
// 非法输入返回描述性错误。
func Parse(addr string) (host string, port uint16, err error) {
	s := strings.TrimSpace(addr)
	if s == "" {
		return "", 0, fmt.Errorf("服务器地址为空")
	}

	var portStr string
	if strings.HasPrefix(s, "[") {
		end := strings.IndexByte(s, ']')
		if end < 0 {
			return "", 0, fmt.Errorf("IPv6 地址缺少右括号: %q", addr)
		}
		host = s[1:end]
		if host == "" || !strings.Contains(host, ":") || net.ParseIP(host) == nil {
			return "", 0, fmt.Errorf("方括号内不是合法 IPv6 地址: %q", addr)
		}
		rest := s[end+1:]
		if rest != "" {
			if !strings.HasPrefix(rest, ":") {
				return "", 0, fmt.Errorf("IPv6 地址后存在多余字符: %q", addr)
			}
			portStr = rest[1:]
			if portStr == "" {
				return "", 0, fmt.Errorf("端口为空: %q", addr)
			}
		}
	} else {
		if strings.ContainsAny(s, "[]") {
			return "", 0, fmt.Errorf("地址包含非法方括号: %q", addr)
		}
		switch strings.Count(s, ":") {
		case 0:
			host = s
		case 1:
			i := strings.IndexByte(s, ':')
			host, portStr = s[:i], s[i+1:]
			if portStr == "" {
				return "", 0, fmt.Errorf("端口为空: %q", addr)
			}
		default:
			return "", 0, fmt.Errorf("IPv6 地址必须使用方括号: %q", addr)
		}
	}

	if host == "" {
		return "", 0, fmt.Errorf("主机为空: %q", addr)
	}
	if net.ParseIP(host) == nil {
		if err := validateHostname(host); err != nil {
			return "", 0, err
		}
	}

	port = DefaultPort
	if portStr != "" {
		for i := 0; i < len(portStr); i++ {
			if portStr[i] < '0' || portStr[i] > '9' {
				return "", 0, fmt.Errorf("端口不是十进制数字: %q", portStr)
			}
		}
		n, err := strconv.ParseUint(portStr, 10, 16)
		if err != nil || n == 0 {
			return "", 0, fmt.Errorf("端口超出范围 1-65535: %q", portStr)
		}
		port = uint16(n)
	}
	return host, port, nil
}

// Format 把 host 与端口拼成可用于 Minecraft 参数的 host:port；IPv6 自动加方括号。
func Format(host string, port uint16) string {
	return net.JoinHostPort(host, strconv.Itoa(int(port)))
}

// validateHostname 校验域名语法：点分标签、字母数字与连字符、不以连字符开头结尾。
func validateHostname(host string) error {
	if len(host) > 253 {
		return fmt.Errorf("主机名过长: %q", host)
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" {
			return fmt.Errorf("主机名包含空标签: %q", host)
		}
		if len(label) > 63 {
			return fmt.Errorf("主机名标签过长: %q", host)
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return fmt.Errorf("主机名标签不能以连字符开头或结尾: %q", host)
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-'
			if !ok {
				return fmt.Errorf("主机名包含非法字符: %q", host)
			}
		}
	}
	return nil
}
