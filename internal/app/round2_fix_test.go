package app

import (
	"strings"
	"testing"
)

// 联机组网配置写入加密凭据：密钥只写不回显，状态回报「已配置」与 easytier-core 路径；空值不覆盖已有配置。
func TestSaveTunnelSettings(t *testing.T) {
	a, ctx := newGapFixApp(t)
	if err := a.cmdStartTunnel(ctx, "net-1"); err == nil || !strings.Contains(err.Error(), "组网设置") {
		t.Fatalf("未配置密钥时 StartTunnel err = %v", err)
	}
	st, err := a.cmdTunnelStatus(ctx)
	if err != nil || st.KeySet || st.Binary != "" {
		t.Fatalf("初始 TunnelStatus = %+v err=%v", st, err)
	}
	if err := a.cmdSaveTunnelSettings(ctx, "  secret-key  ", " /opt/easytier-core "); err != nil {
		t.Fatalf("cmdSaveTunnelSettings: %v", err)
	}
	st, err = a.cmdTunnelStatus(ctx)
	if err != nil || !st.KeySet || st.Binary != "/opt/easytier-core" {
		t.Fatalf("保存后 TunnelStatus = %+v err=%v", st, err)
	}
	if err := a.cmdSaveTunnelSettings(ctx, "", ""); err != nil {
		t.Fatalf("cmdSaveTunnelSettings(empty): %v", err)
	}
	st, err = a.cmdTunnelStatus(ctx)
	if err != nil || !st.KeySet || st.Binary != "/opt/easytier-core" {
		t.Fatalf("空值不应清空配置: %+v err=%v", st, err)
	}
}
