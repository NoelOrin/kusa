package config

import "fmt"

// LogSettings 是启动器日志级别与磁盘保留策略。
type LogSettings struct {
	// Debug 开启 Debug 级启动器日志；关闭时为 Info。
	Debug bool `json:"debug"`
	// RetainDays 是 logs/ 目录日志保留天数；0 表示不按天数清理。
	RetainDays int `json:"retainDays"`
	// MaxSizeMB 是 logs/ 目录总容量上限（MB）；0 表示不按容量清理。
	MaxSizeMB int `json:"maxSizeMB"`
}

// DefaultLogSettings 返回默认日志配置：7 天、64 MB，关闭 Debug。
func DefaultLogSettings() LogSettings {
	return LogSettings{RetainDays: 7, MaxSizeMB: 64}
}

// Validate 校验保留范围；0 表示不限制。
func (l LogSettings) Validate() error {
	if l.RetainDays < 0 || l.RetainDays > 365 {
		return fmt.Errorf("log.retainDays 必须在 0-365 之间，当前 %d", l.RetainDays)
	}
	if l.MaxSizeMB < 0 || l.MaxSizeMB > 4096 {
		return fmt.Errorf("log.maxSizeMB 必须在 0-4096 之间，当前 %d", l.MaxSizeMB)
	}
	return nil
}
