package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/net"
)

// updateTestServer 提供测试用更新清单与更新包；advertisedSHA 为空时按更新包计算。
func updateTestServer(t *testing.T, pkg []byte, advertisedSHA string) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed.json":
			sum := advertisedSHA
			if sum == "" {
				digest := sha256.Sum256(pkg)
				sum = hex.EncodeToString(digest[:])
			}
			body, err := json.Marshal(map[string]any{
				"version": "0.2.0", "url": srv.URL + "/kusa-0.2.0.zip",
				"sha256": sum, "notes": "fix", "publishedAt": 1700000000,
			})
			if err != nil {
				t.Errorf("marshal feed: %v", err)
			}
			_, _ = w.Write(body)
		case "/kusa-0.2.0.zip":
			_, _ = w.Write(pkg)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func configureUpdateFeed(t *testing.T, a *App, feedURL string) {
	t.Helper()
	view := settingsViewFromConfig(a.Config)
	view.UpdateFeedURL = feedURL
	if err := a.cmdSaveSettings(context.Background(), view); err != nil {
		t.Fatalf("cmdSaveSettings: %v", err)
	}
}

func findUpdateTask(t *testing.T, a *App) (int64, string, bool) {
	t.Helper()
	for _, task := range a.cmdSnapshotTasks().Tasks {
		if task.Kind == "update" {
			return task.ID, task.Status, task.CanRetry
		}
	}
	t.Fatal("未登记更新任务")
	return 0, "", false
}

func TestApplyUpdateSuccessRegistersTaskAndLaunchesInstaller(t *testing.T) {
	pkg := []byte("new launcher package")
	srv := updateTestServer(t, pkg, "")
	a, fake := newTestApp(t)
	var progress []event.UpdateProgress
	a.Bus.Subscribe(event.TopicUpdateProgress, func(payload any) {
		progress = append(progress, payload.(event.UpdateProgress))
	})
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if a.Commands.ApplyUpdate == nil {
		t.Fatal("Commands 未注入 ApplyUpdate")
	}
	configureUpdateFeed(t, a, srv.URL+"/feed.json")
	view, err := a.cmdCheckUpdate(context.Background(), "")
	if err != nil || !view.Available || view.Version != "0.2.0" {
		t.Fatalf("cmdCheckUpdate = %+v, err=%v", view, err)
	}
	if err := a.cmdApplyUpdate(context.Background()); err != nil {
		t.Fatalf("cmdApplyUpdate: %v", err)
	}
	wantPath := filepath.Join(a.CacheDir, "update", "kusa-0.2.0.zip")
	fake.mu.Lock()
	gotPath := fake.detachPath
	fake.mu.Unlock()
	if gotPath != wantPath {
		t.Fatalf("detachPath = %q, want %q", gotPath, wantPath)
	}
	data, err := os.ReadFile(wantPath)
	if err != nil || string(data) != string(pkg) {
		t.Fatalf("更新包内容错误: %q, %v", data, err)
	}
	stages := make(map[string]bool)
	for _, p := range progress {
		if p.Version != "0.2.0" {
			t.Fatalf("进度事件版本 = %q", p.Version)
		}
		stages[p.Stage] = true
	}
	for _, stage := range []string{event.UpdateStageDownloading, event.UpdateStageVerifying, event.UpdateStageInstalling} {
		if !stages[stage] {
			t.Fatalf("缺少阶段 %q: %+v", stage, progress)
		}
	}
	if _, status, _ := findUpdateTask(t, a); status != "done" {
		t.Fatalf("更新任务状态 = %q, want done", status)
	}
	if err := a.cmdApplyUpdate(context.Background()); err == nil {
		t.Fatal("安装成功后不应还能重复应用同一更新")
	}
}

func TestApplyUpdateChecksumFailureRecordsFailedTask(t *testing.T) {
	pkg := []byte("tampered package")
	srv := updateTestServer(t, pkg, strings.Repeat("0", 64))
	a, fake := newTestApp(t)
	var stages []string
	a.Bus.Subscribe(event.TopicUpdateProgress, func(payload any) {
		stages = append(stages, payload.(event.UpdateProgress).Stage)
	})
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	configureUpdateFeed(t, a, srv.URL+"/feed.json")
	if view, err := a.cmdCheckUpdate(context.Background(), ""); err != nil || !view.Available {
		t.Fatalf("cmdCheckUpdate = %+v, err=%v", view, err)
	}
	err := a.cmdApplyUpdate(context.Background())
	if !errors.Is(err, net.ErrChecksumMismatch) {
		t.Fatalf("err = %v，应返回 net.ErrChecksumMismatch", err)
	}
	fake.mu.Lock()
	gotPath := fake.detachPath
	fake.mu.Unlock()
	if gotPath != "" {
		t.Fatalf("校验失败不应启动安装器: %q", gotPath)
	}
	if _, statErr := os.Stat(filepath.Join(a.CacheDir, "update", "kusa-0.2.0.zip")); !os.IsNotExist(statErr) {
		t.Fatalf("校验失败后更新包仍存在: %v", statErr)
	}
	for _, stage := range stages {
		if stage == event.UpdateStageInstalling {
			t.Fatalf("校验失败不应进入安装阶段: %v", stages)
		}
	}
	if _, status, canRetry := findUpdateTask(t, a); status != "failed" || !canRetry {
		t.Fatalf("更新任务状态 = %q canRetry=%v, want failed/true", status, canRetry)
	}
}

func TestApplyUpdateLaunchFailureRecordsFailedTask(t *testing.T) {
	pkg := []byte("new launcher package")
	srv := updateTestServer(t, pkg, "")
	a, fake := newTestApp(t)
	fake.detachErr = errors.New("detach failed")
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	configureUpdateFeed(t, a, srv.URL+"/feed.json")
	if view, err := a.cmdCheckUpdate(context.Background(), ""); err != nil || !view.Available {
		t.Fatalf("cmdCheckUpdate = %+v, err=%v", view, err)
	}
	err := a.cmdApplyUpdate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "启动更新安装器失败") {
		t.Fatalf("err = %v，应返回启动安装器失败", err)
	}
	if _, status, canRetry := findUpdateTask(t, a); status != "failed" || !canRetry {
		t.Fatalf("更新任务状态 = %q canRetry=%v, want failed/true", status, canRetry)
	}
}

func TestApplyUpdateRequiresPendingUpdate(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := a.cmdApplyUpdate(context.Background()); err == nil {
		t.Fatal("未检查更新时应用应报错")
	}
	if tasks := a.cmdSnapshotTasks().Tasks; len(tasks) != 0 {
		t.Fatalf("未开始应用不应登记任务: %+v", tasks)
	}
}
