package ui

import "testing"

func TestLogRingResizeAndUnlimited(t *testing.T) {
	r := NewLogRing(5)
	for i := 1; i <= 4; i++ {
		r.Push(LogLine{Seq: uint64(i)})
	}
	r.Resize(2)
	if lines := r.Lines(); len(lines) != 2 || lines[0].Seq != 3 || lines[1].Seq != 4 {
		t.Fatalf("缩小容量应保留最新行: %+v", lines)
	}
	r.Resize(0)
	for i := 5; i <= 10; i++ {
		r.Push(LogLine{Seq: uint64(i)})
	}
	if lines := r.Lines(); len(lines) != 8 || lines[0].Seq != 3 || lines[7].Seq != 10 {
		t.Fatalf("不限容量应保留全部行: %+v", lines)
	}
	if r.Limit() != 0 {
		t.Fatalf("Limit() = %d, want 0", r.Limit())
	}
}
