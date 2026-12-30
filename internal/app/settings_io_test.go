package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/ui"
)

func TestExportImportSettingsRoundTrip(t *testing.T) {
	a, _ := newTestApp(t)
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	cfg := a.configSnapshot()
	cfg.Manage.HTTPProtocol = "http2"
	cfg.UI.MaxLogLines = 4321
	if err := a.SetConfig(ctx, cfg); err != nil {
		t.Fatalf("SetConfig: %v", err)
	}
	dest := filepath.Join(t.TempDir(), "kusa-settings.json")
	if err := a.cmdExportSettings(ctx, dest); err != nil {
		t.Fatalf("cmdExportSettings: %v", err)
	}
	if err := a.cmdExportSettings(ctx, ""); err == nil {
		t.Fatal("空导出路径应报错")
	}
	// 改回默认后导入应恢复导出的值。
	cfg2 := a.configSnapshot()
	cfg2.Manage.HTTPProtocol = "auto"
	cfg2.UI.MaxLogLines = 1000
	if err := a.SetConfig(ctx, cfg2); err != nil {
		t.Fatalf("SetConfig 2: %v", err)
	}
	if err := a.cmdImportSettings(ctx, dest); err != nil {
		t.Fatalf("cmdImportSettings: %v", err)
	}
	got := a.configSnapshot()
	if got.Manage.HTTPProtocol != "http2" || got.UI.MaxLogLines != 4321 {
		t.Fatalf("导入未恢复配置: %+v / %+v", got.Manage, got.UI)
	}
	if _, err := os.Stat(filepath.Join(a.DataDir, config.FileName+".bak")); err != nil {
		t.Fatalf("导入前应备份旧配置: %v", err)
	}
	if err := a.cmdImportSettings(ctx, filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("不存在的导入文件应报错")
	}
}

func TestListFeedbackParsesGitHubIssues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/NoelOrin/kusa/issues" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"number":7,"title":"Bug A","state":"open","html_url":"https://github.com/NoelOrin/kusa/issues/7","labels":[{"name":"bug"}],"updated_at":"2026-12-30T01:00:00Z"}]`)
	}))
	defer srv.Close()
	old := feedbackAPIBase
	feedbackAPIBase = srv.URL
	defer func() { feedbackAPIBase = old }()
	a, _ := newTestApp(t)
	items, err := a.cmdListFeedback(context.Background())
	if err != nil {
		t.Fatalf("cmdListFeedback: %v", err)
	}
	if len(items) != 1 || items[0].Number != 7 || items[0].Title != "Bug A" || items[0].State != "open" || len(items[0].Labels) != 1 || items[0].URL == "" {
		t.Fatalf("items = %+v", items)
	}
	var _ = ui.FeedbackItemView{}
}
