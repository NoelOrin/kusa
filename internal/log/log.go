// Package log 提供 kusa 的分级日志。
//
// 用 stdlib slog 而不是自造轮子；本包只做默认输出与级别的约定，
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

// New 构造一个写到 w 的文本日志器。
func New(w io.Writer, level Level) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level}))
}

// Discard 返回丢弃全部日志的日志器，用于测试。
func Discard() *slog.Logger {
	return New(io.Discard, slog.LevelError+1)
}
