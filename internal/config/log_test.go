package config

import (
	"testing"
)

func TestLogSettingsDefaultsAndValidation(t *testing.T) {
	cfg := Default()
	if cfg.Log.Debug || cfg.Log.RetainDays != 7 || cfg.Log.MaxSizeMB != 64 {
		t.Fatalf("日志默认配置异常: %+v", cfg.Log)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("默认日志配置应合法: %v", err)
	}
	unlimited := Default()
	unlimited.Log.RetainDays = 0
	unlimited.Log.MaxSizeMB = 0
	if err := unlimited.Validate(); err != nil {
		t.Fatalf("0 表示不限制，应合法: %v", err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*LogSettings)
	}{
		{"negative days", func(l *LogSettings) { l.RetainDays = -1 }},
		{"days too large", func(l *LogSettings) { l.RetainDays = 366 }},
		{"negative size", func(l *LogSettings) { l.MaxSizeMB = -1 }},
		{"size too large", func(l *LogSettings) { l.MaxSizeMB = 4097 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Default()
			tc.mutate(&c.Log)
			if err := c.Validate(); err == nil {
				t.Fatalf("期望校验失败: %+v", c.Log)
			}
		})
	}
}

func TestLogSettingsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	cfg.Log = LogSettings{Debug: true, RetainDays: 30, MaxSizeMB: 128}
	if err := Save(dir, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Log != cfg.Log {
		t.Fatalf("Load Log = %+v, want %+v", got.Log, cfg.Log)
	}
}
