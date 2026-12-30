package link

import (
	"fmt"

	"github.com/NoelOrin/kusa/internal/serveraddr"
)

// ValidateAddr 解析并规范化服务器地址，返回不含端口的 host 与端口号。
//
// 支持域名、IPv4、方括号包裹的 IPv6；省略端口时默认 25565。
// 非法输入返回描述性错误。
func ValidateAddr(addr string) (host string, port uint16, err error) {
	host, port, err = serveraddr.Parse(addr)
	if err != nil {
		return "", 0, fmt.Errorf("link: %w", err)
	}
	return host, port, nil
}
