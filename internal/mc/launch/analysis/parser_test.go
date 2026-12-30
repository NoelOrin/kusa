package analysis

import (
	"strings"
	"testing"
)

func feedAll(p *Parser, raws ...string) []Line {
	var out []Line
	for _, raw := range raws {
		out = append(out, p.Feed(raw)...)
	}
	out = append(out, p.Finish()...)
	return out
}

func TestFeedLevels(t *testing.T) {
	p := &Parser{}
	lines := feedAll(p,
		"[12:34:56] [main/INFO]: hello world",
		"[12:34:56] [Render thread/WARN]: [SomeLogger]: careful",
		"[12:34:56] [main/ERROR]: boom",
		"[12:34:56] [main/FATAL]: dead",
	)
	if len(lines) != 4 {
		t.Fatalf("lines = %d: %+v", len(lines), lines)
	}
	wantLevels := []Level{LevelInfo, LevelWarn, LevelError, LevelFatal}
	for i, want := range wantLevels {
		if lines[i].Level != want {
			t.Fatalf("lines[%d].Level = %q, want %q", i, lines[i].Level, want)
		}
		if lines[i].Seq != i+1 {
			t.Fatalf("lines[%d].Seq = %d", i, lines[i].Seq)
		}
	}
	if lines[0].Thread != "main" || lines[0].Message != "hello world" || lines[0].Raw == "" {
		t.Fatalf("line0 = %+v", lines[0])
	}
	if lines[1].Thread != "Render thread" || lines[1].Logger != "SomeLogger" || lines[1].Message != "careful" {
		t.Fatalf("line1 = %+v", lines[1])
	}
}

func TestFeedSeparatesDebugAndTrace(t *testing.T) {
	p := &Parser{}
	lines := feedAll(p,
		"[12:34:56] [main/TRACE]: trace detail",
		"[12:34:56] [main/DEBUG]: debug detail",
		"[12:34:56] [main/INFO]: info detail",
	)
	if len(lines) != 3 {
		t.Fatalf("lines = %d: %+v", len(lines), lines)
	}
	if lines[0].Level != LevelTrace || lines[1].Level != LevelDebug || lines[2].Level != LevelInfo {
		t.Fatalf("levels = %q/%q/%q", lines[0].Level, lines[1].Level, lines[2].Level)
	}
}

func TestFeedStackTraceContinuation(t *testing.T) {
	p := &Parser{}
	if got := p.Feed("[12:34:56] [main/ERROR]: crashed"); len(got) != 0 {
		t.Fatalf("首行应等待续行，得到 %+v", got)
	}
	if got := p.Feed("\tat foo.Bar.run(Bar.java:10)"); len(got) != 0 {
		t.Fatalf("续行不应单独输出，得到 %+v", got)
	}
	if got := p.Feed("Caused by: java.lang.RuntimeException"); len(got) != 0 {
		t.Fatalf("续行不应单独输出，得到 %+v", got)
	}
	got := p.Feed("[12:34:57] [main/INFO]: next")
	if len(got) != 1 {
		t.Fatalf("收到新日志头应产出上一条，得到 %+v", got)
	}
	if got[0].Level != LevelError || !strings.Contains(got[0].Message, "foo.Bar.run") || !strings.Contains(got[0].Message, "Caused by") {
		t.Fatalf("堆栈未合并: %+v", got[0])
	}
	last := p.Finish()
	if len(last) != 1 || last[0].Message != "next" {
		t.Fatalf("Finish = %+v", last)
	}
}

func TestFeedMalformedPassthrough(t *testing.T) {
	p := &Parser{}
	got := p.Feed("not a standard log line")
	if len(got) != 1 {
		t.Fatalf("无法识别的行应原样透传，得到 %+v", got)
	}
	if got[0].Level != LevelInfo || got[0].Raw != "not a standard log line" || got[0].Message != "not a standard log line" {
		t.Fatalf("line = %+v", got[0])
	}
	if got[0].Seq != 1 {
		t.Fatalf("Seq = %d", got[0].Seq)
	}
}

func TestFinishFlushesPending(t *testing.T) {
	p := &Parser{}
	if got := p.Feed("[12:00:00] [main/INFO]: single"); len(got) != 0 {
		t.Fatalf("Feed = %+v", got)
	}
	got := p.Finish()
	if len(got) != 1 || got[0].Message != "single" {
		t.Fatalf("Finish = %+v", got)
	}
	if got := p.Finish(); len(got) != 0 {
		t.Fatalf("重复 Finish 应为空: %+v", got)
	}
}
