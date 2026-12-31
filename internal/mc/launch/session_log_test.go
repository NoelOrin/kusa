package launch

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

func TestSessionLogsStructuredLifecycle(t *testing.T) {
	script := fakeJavaScriptFile(t, "echo '[12:00:00] [main/INFO]: hello'; exit 0")
	opts := sessionOptions(t, script, offlineIdentity(t))
	var buf bytes.Buffer
	opts.Log = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	s := NewSession(opts, nil)
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	res := s.Wait()
	if res.State != StateExited || res.ExitCode != 0 {
		t.Fatalf("result = %+v", res)
	}
	out := buf.String()
	for _, want := range []string{"游戏会话结束", "instance=test-session", "state=exited", "exit_code=0", "duration_ms="} {
		if !strings.Contains(out, want) {
			t.Fatalf("缺少结构化会话日志 %q: %q", want, out)
		}
	}
}
