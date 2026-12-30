package config

import "testing"

func TestParseFillsDefaultsAndRejectsUnknown(t *testing.T) {
	cfg, err := Parse([]byte(`{"language":"en-US","manage":{"httpProtocol":"http2"}}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.Language != "en-US" {
		t.Fatalf("Language = %q", cfg.Language)
	}
	if cfg.Manage.HTTPProtocol != "http2" || !cfg.Manage.AutoInstallDeps || cfg.UI.MaxLogLines != 1000 || cfg.Network.ProxyMode != "system" {
		t.Fatalf("导入未填充默认值: %+v / %+v / %+v", cfg.Manage, cfg.UI, cfg.Network)
	}
	if _, err := Parse([]byte(`{"unknownField":1}`)); err == nil {
		t.Fatal("未知字段应被拒绝")
	}
	if _, err := Parse([]byte(`{"manage":{"httpProtocol":"http9"}}`)); err == nil {
		t.Fatal("非法字段值应在导入时校验失败")
	}
}
