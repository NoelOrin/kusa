package update

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/net"
)

func TestCheckerLogsFeedFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	var buf bytes.Buffer
	c := NewChecker(nil, net.New(1), t.TempDir(), srv.URL+"/feed.json")
	c.Log = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	if _, err := c.Check(context.Background()); err == nil {
		t.Fatal("期望清单获取失败")
	}
	if !strings.Contains(buf.String(), "获取更新清单失败") {
		t.Fatalf("缺少结构化更新日志: %q", buf.String())
	}
}
