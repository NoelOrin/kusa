package app

import (
	"time"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/log"
)

// levelFromLogConfig 把日志配置映射为 slog 级别。
func levelFromLogConfig(cfg config.LogSettings) log.Level {
	if cfg.Debug {
		return log.Debug
	}
	return log.Info
}

// syncLogRetention 热切换日志级别并按保留策略清理旧日志。
func (a *App) syncLogRetention(cfg config.LogSettings) {
	if a.logLevel != nil {
		a.logLevel.Set(levelFromLogConfig(cfg))
	}
	active := ""
	if a.logFile != nil {
		active = a.logFile.Path()
	}
	maxBytes := int64(cfg.MaxSizeMB) * 1024 * 1024
	if err := log.Prune(a.LogsDir, time.Now(), cfg.RetainDays, maxBytes, active); err != nil && a.Log != nil {
		a.Log.Warn("清理旧日志失败", log.KeyErr, err)
	}
}
