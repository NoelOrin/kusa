package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

func TestLogPauseClearAndCopy(t *testing.T) {
	s := NewState(i18n.LangChinese)
	var copied string
	s.Commands.CopyText = func(_ context.Context, text string) error { copied = text; return nil }
	s.pushLog(LogLine{Seq: 1, Instance: "a", Line: "alpha start"})
	s.pushLog(LogLine{Seq: 2, Instance: "a", Line: "beta error"})
	s.LogFilter = "error"
	s.copyFilteredLogs()
	if copied != "beta error" {
		t.Fatalf("copyFilteredLogs = %q", copied)
	}
	s.LogFilter = ""
	s.toggleLogPause()
	if !s.LogPaused {
		t.Fatal("expected paused")
	}
	s.pushLog(LogLine{Seq: 3, Instance: "a", Line: "gamma"})
	paused := s.filteredLogs()
	if len(paused) != 2 {
		t.Fatalf("paused view should stay frozen, got %d lines", len(paused))
	}
	s.copyRecentLogs()
	if !strings.Contains(copied, "alpha start") || strings.Contains(copied, "gamma") {
		t.Fatalf("copyRecentLogs while paused = %q", copied)
	}
	s.toggleLogPause()
	if got := s.filteredLogs(); len(got) != 3 {
		t.Fatalf("resumed view should catch up, got %d", len(got))
	}
	s.clearLogs()
	if s.logs.Len() != 0 || len(s.RecentLog) != 0 {
		t.Fatalf("clearLogs did not clear buffer: len=%d recent=%d", s.logs.Len(), len(s.RecentLog))
	}
}

func TestTunnelUIActionsAndRoomErrors(t *testing.T) {
	s := NewState(i18n.LangChinese)
	s.TunnelNetwork = "alpha"
	s.Commands.StartTunnel = func(_ context.Context, n string) error {
		if n != "alpha" {
			t.Errorf("network = %q", n)
		}
		return nil
	}
	stopped := false
	s.Commands.StopTunnel = func(context.Context) error { stopped = true; return nil }
	s.startTunnel()
	if !s.Tunnel.Running || s.Tunnel.Network != "alpha" {
		t.Fatalf("Tunnel after start = %+v", s.Tunnel)
	}
	s.stopTunnel()
	if !stopped || s.Tunnel.Running {
		t.Fatalf("Tunnel after stop = %+v stopped=%v", s.Tunnel, stopped)
	}
	s.Commands.JoinRoom = func(context.Context, string) error { return errors.New("房间服务尚未接入") }
	s.RoomCode = "123456"
	s.joinRoom()
	if !strings.Contains(s.LastError, "尚未接入") {
		t.Fatalf("room LastError = %q", s.LastError)
	}
}

func TestOpenURLFallbackCopiesURL(t *testing.T) {
	s := NewState(i18n.LangChinese)
	var copied string
	s.Commands.OpenURL = func(context.Context, string) error { return errors.New("open failed") }
	s.Commands.CopyText = func(_ context.Context, text string) error { copied = text; return nil }
	url := helpLinks()[1].url
	s.openURL(url)
	if copied != url || s.LastError != s.tr(i18n.ErrorOpenUrlCopied) {
		t.Fatalf("fallback copied=%q LastError=%q", copied, s.LastError)
	}
	links := helpLinks()
	if len(links) != 2 || !strings.HasPrefix(links[0].url, "https://github.com/") {
		t.Fatalf("unexpected help links: %+v", links)
	}
}

func TestCrashDetailCopyIncludesAdviceAndEvidence(t *testing.T) {
	s := NewState(i18n.LangChinese)
	cv := CrashView{
		At: 1700000000, Instance: "survival", Reason: "exit code 1",
		Cause: "out_of_memory", Evidence: []string{"java.lang.OutOfMemoryError: Java heap space"}, LogPath: "/tmp/a.log",
	}
	if _, ok := crashAdviceKey(cv.Cause); !ok {
		t.Fatal("expected advice key")
	}
	text := crashReportText(s, cv)
	if !strings.Contains(text, "OutOfMemoryError") || !strings.Contains(text, s.tr(i18n.CrashAdvice)) {
		t.Fatalf("crash report text missing details:\n%s", text)
	}
}
