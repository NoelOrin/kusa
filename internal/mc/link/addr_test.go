package link

import (
	"strings"
	"testing"
)

func TestValidateAddr(t *testing.T) {
	host, port, err := ValidateAddr("  mc.example.com:25566  ")
	if err != nil {
		t.Fatalf("ValidateAddr() 出错: %v", err)
	}
	if host != "mc.example.com" || port != 25566 {
		t.Fatalf("ValidateAddr() = (%q, %d), want (mc.example.com, 25566)", host, port)
	}
	if _, _, err := ValidateAddr("bad host"); err == nil || !strings.HasPrefix(err.Error(), "link: ") {
		t.Fatalf("非法地址应返回带 link 前缀的错误，得到 %v", err)
	}
}
