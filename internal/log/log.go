// Package log 提供 kusa 的分级日志、文件轮转、保留清理与统一脱敏。
//
// 用 stdlib slog 而不是自造轮子；本包只做默认输出、级别、落盘与脱敏约定，
// 让调用方拿到的始终是 *slog.Logger，不引入第二套日志 API。
package log

import (
	"io"
	"log/slog"
)

// Level 是本进程使用的日志级别。
type Level = slog.Level

const (
	Debug = slog.LevelDebug
	Info  = slog.LevelInfo
	Warn  = slog.LevelWarn
	Error = slog.LevelError
)

// 结构化日志字段名的唯一来源。
const (
	KeyInstance = "instance"
	KeyVersion  = "version"
	KeyStage    = "stage"
	KeySource   = "source"
	KeyDest     = "dest"
	KeyErr      = "err"
)

// MaxFileBytes 是单个日志文件的默认轮转阈值（16 MiB）。
const MaxFileBytes int64 = 16 << 20

// LevelVar 构造可运行时变更的日志级别。
func LevelVar(level Level) *slog.LevelVar {
	v := new(slog.LevelVar)
	v.Set(level)
	return v
}

// New 构造一个写到 w 的文本日志器；级别由 level 动态控制。
func New(w io.Writer, level *slog.LevelVar) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level}))
}

// OrDiscard 在可选日志器为空时返回丢弃日志器。
func OrDiscard(l *slog.Logger) *slog.Logger {
	if l == nil {
		return Discard()
	}
	return l
}

// Discard 返回丢弃全部日志的日志器，用于测试。
func Discard() *slog.Logger {
	return New(io.Discard, LevelVar(slog.LevelError+1))
}
