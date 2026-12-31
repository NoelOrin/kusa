package net

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloaderLogsFailures(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	var buf bytes.Buffer
	d := New(1)
	d.Log = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	dest := filepath.Join(t.TempDir(), "missing.jar")
	err := d.Download(context.Background(), Task{URL: srv.URL + "/missing.jar", Dest: dest})
	if err == nil {
		t.Fatal("期望下载失败")
	}
	out := buf.String()
	if !strings.Contains(out, "下载源尝试失败") || !strings.Contains(out, "下载全部地址失败") || !strings.Contains(out, "dest=") {
		t.Fatalf("缺少结构化下载日志: %q", out)
	}
}
