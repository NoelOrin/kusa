package app

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/mc/version"
)

func installFakeJavaForLaunchTest(t *testing.T, a *App) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "java")
	script := "#!/bin/sh\nif [ \"$1\" = \"-version\" ]; then echo 'openjdk version \"17.0.9\"' >&2; exit 0; fi\nexit 0\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := a.configSnapshot()
	cfg.JavaPath = path
	if err := a.SetConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
}

func writeMinimalInstanceManifest(t *testing.T, a *App, name string, m version.Manifest) {
	t.Helper()
	dir := filepath.Join(a.Root, "versions", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if m.ID == "" {
		m.ID = name
	}
	m.MainClass = "Main"
	if m.GameVersion == "" {
		m.GameVersion = "1.20.4"
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLaunchPreparationIsListedAndCancellable(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	installFakeJavaForLaunchTest(t, a)
	if err := a.cmdCreateInstance(context.Background(), "prep-inst", "1.20.4"); err != nil {
		t.Fatal(err)
	}
	writeMinimalInstanceManifest(t, a, "prep-inst", version.Manifest{})
	cfg := a.configSnapshot()
	cfg.Launch.PreLaunchCommand = "sleep 30"
	cfg.Launch.PreLaunchWait = true
	if err := a.SetConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}

	stages := make(chan string, 32)
	unsub := a.Bus.Subscribe(event.TopicLaunchStage, func(payload any) {
		if st, ok := payload.(event.LaunchStage); ok {
			stages <- st.Stage
		}
	})
	defer unsub()

	result := make(chan error, 1)
	go func() { result <- a.cmdLaunch(context.Background(), "prep-inst") }()
	deadline := time.After(5 * time.Second)
	seenPrelaunch := false
	for !seenPrelaunch {
		select {
		case s := <-stages:
			if s == "prelaunch" {
				seenPrelaunch = true
			}
		case <-deadline:
			t.Fatal("未进入 prelaunch 准备阶段")
		}
	}
	found := false
	for _, s := range a.cmdListSessions() {
		if s.Instance == "prep-inst" && s.State == "starting" {
			found = true
		}
	}
	if !found {
		t.Fatal("准备中的实例应出现在会话列表中以便取消")
	}
	if err := a.cmdCancelLaunch(context.Background(), "prep-inst"); err != nil {
		t.Fatalf("取消准备失败: %v", err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("用户取消启动准备应静默结束，不应作为失败返回: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("取消后启动流程未退出")
	}
	if len(a.cmdListSessions()) != 0 {
		t.Fatalf("取消后会话仍在列表: %+v", a.cmdListSessions())
	}
}

func TestLaunchPreflightCompletesMissingClientJar(t *testing.T) {
	payload := []byte("client-jar-payload")
	sum := sha1.Sum(payload)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	installFakeJavaForLaunchTest(t, a)
	if err := a.cmdCreateInstance(context.Background(), "preflight-inst", "1.20.4"); err != nil {
		t.Fatal(err)
	}
	writeMinimalInstanceManifest(t, a, "preflight-inst", version.Manifest{
		Downloads: version.Downloads{Client: &version.Artifact{URL: srv.URL + "/client.jar", SHA1: hex.EncodeToString(sum[:]), Size: int64(len(payload))}},
	})
	if err := a.cmdLaunch(context.Background(), "preflight-inst"); err != nil {
		t.Fatalf("启动补齐失败: %v", err)
	}
	jar := filepath.Join(a.Root, "versions", "preflight-inst", "preflight-inst.jar")
	got, err := os.ReadFile(jar)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("客户端 jar 未补齐: %q err=%v", got, err)
	}
}

func TestLaunchPreflightReusesLocalAssetIndexOffline(t *testing.T) {
	indexBody := []byte(`{"id":"5","objects":{}}`)
	sum := sha1.Sum(indexBody)
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	installFakeJavaForLaunchTest(t, a)
	if err := a.cmdCreateInstance(context.Background(), "offline-index", "1.20.4"); err != nil {
		t.Fatal(err)
	}
	writeMinimalInstanceManifest(t, a, "offline-index", version.Manifest{
		AssetIndex: &version.AssetIndex{ID: "5", URL: "http://127.0.0.1:1/assets/5.json", SHA1: hex.EncodeToString(sum[:])},
	})
	// 已安装的资源索引落盘；清单里的远程地址不可达，启动准备必须复用本地副本而不联网。
	local := filepath.Join(a.Root, "assets", "indexes", "5.json")
	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(local, indexBody, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdLaunch(context.Background(), "offline-index"); err != nil {
		t.Fatalf("本地存在资源索引时启动准备不应联网: %v", err)
	}
}
