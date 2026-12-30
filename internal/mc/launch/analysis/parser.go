// Package analysis 解析 Minecraft 游戏日志、脱敏并诊断崩溃原因。
//
// 本包含纯函数与状态机，不读写磁盘也不含 UI 文案。
package analysis

import (
	"regexp"
	"strings"
)

// Level 是日志等级。
type Level string

const (
	// LevelInfo 表示普通信息（含 DEBUG/TRACE）。
	LevelInfo Level = "INFO"
	// LevelDebug 表示调试信息。
	LevelDebug Level = "DEBUG"
	// LevelTrace 表示追踪信息。
	LevelTrace Level = "TRACE"
	// LevelWarn 表示警告。
	LevelWarn Level = "WARN"
	// LevelError 表示错误。
	LevelError Level = "ERROR"
	// LevelFatal 表示致命错误。
	LevelFatal Level = "FATAL"
)

// Line 是一行解析后的日志（堆栈续行合并进上一条）。
type Line struct {
	// Seq 是递增行号。
	Seq int
	// Level 是日志等级。
	Level Level
	// Thread 是线程名。
	Thread string
	// Logger 是日志记录器名（可选）。
	Logger string
	// Message 是日志消息，续行以换行拼接。
	Message string
	// Raw 是原始日志行（仅首行）。
	Raw string
}

var headerPattern = regexp.MustCompile(`^(?:\[[0-9]{1,2}:[0-9]{2}:[0-9]{2}(?:[.,][0-9]{1,6})?\]\s*)?\[([^\]\r\n]+?)/(TRACE|DEBUG|INFO|WARN|ERROR|FATAL|ALL|OFF)\]:?\s*(.*)$`)

var loggerPattern = regexp.MustCompile(`^\[([^\]]+)\]:\s*(.*)$`)

// Parser 逐行解析日志，并合并堆栈续行。
//
// 最后一条日志在收到下一条日志头或调用 Finish 时才产生，以便把续行并入其 Message。
type Parser struct {
	pending *Line
	nextSeq int
}

// Feed 输入一行原始日志，返回因此产生的完整日志行。
func (p *Parser) Feed(raw string) []Line {
	raw = strings.TrimRight(raw, "\r\n")
	var out []Line

	if m := headerPattern.FindStringSubmatch(raw); m != nil {
		if p.pending != nil {
			out = append(out, *p.pending)
		}
		l := p.parseHeader(raw, m)
		p.pending = &l
		return out
	}

	if p.pending != nil {
		// 堆栈、Caused by、... N more 等续行并入上一条消息。
		if p.pending.Message == "" {
			p.pending.Message = raw
		} else {
			p.pending.Message += "\n" + raw
		}
		return nil
	}

	// 首行就无法识别：按 INFO 原样透传。
	p.nextSeq++
	out = append(out, Line{Seq: p.nextSeq, Level: LevelInfo, Message: raw, Raw: raw})
	return out
}

func (p *Parser) parseHeader(raw string, m []string) Line {
	p.nextSeq++
	level := LevelInfo
	switch m[2] {
	case "TRACE":
		level = LevelTrace
	case "DEBUG":
		level = LevelDebug
	case "WARN":
		level = LevelWarn
	case "ERROR":
		level = LevelError
	case "FATAL":
		level = LevelFatal
	}
	logger := ""
	msg := m[3]
	if lm := loggerPattern.FindStringSubmatch(msg); lm != nil {
		logger = lm[1]
		msg = lm[2]
	}
	return Line{
		Seq:     p.nextSeq,
		Level:   level,
		Thread:  m[1],
		Logger:  logger,
		Message: msg,
		Raw:     raw,
	}
}

// Finish 刷新最后一条待定日志。
func (p *Parser) Finish() []Line {
	if p.pending == nil {
		return nil
	}
	out := []Line{*p.pending}
	p.pending = nil
	return out
}
