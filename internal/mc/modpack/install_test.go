package modpack

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/NoelOrin/kusa/internal/mc/install"
	dl "github.com/NoelOrin/kusa/internal/net"
)

type installerCall struct {
	versionID, loaderID, loaderVersion string
}

type fakeInstaller struct {
	mu    sync.Mutex
	calls []installerCall
}

func (f *fakeInstaller) InstallVersion(ctx context.Context, versionID, loaderID, loaderVersion string, onProgress func(install.Progress)) error {
	f.mu.Lock()
	f.calls = append(f.calls, installerCall{versionID: versionID, loaderID: loaderID, loaderVersion: loaderVersion})
	f.mu.Unlock()
	if onProgress != nil {
		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				onProgress(install.Progress{Done: i + 1, Total: 4})
			}(i)
		}
		wg.Wait()
	}
	return nil
}

func (f *fakeInstaller) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func (f *fakeInstaller) first() installerCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) == 0 {
		return installerCall{}
	}
	return f.calls[0]
}

type fakeResolver struct {
	mu    sync.Mutex
	calls []string
	reply map[string]struct{ url, sha1 string }
}

func (f *fakeResolver) ResolveFile(ctx context.Context, projectID, fileID string) (string, string, error) {
	key := projectID + "/" + fileID
	f.mu.Lock()
	f.calls = append(f.calls, key)
	f.mu.Unlock()
	r, ok := f.reply[key]
	if !ok {
		return "", "", fmt.Errorf("no mapping for %s", key)
	}
	return r.url, r.sha1, nil
}

func sha1Hex(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestInstallFullFlow(t *testing.T) {
	const content = "mod-content"
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(content))
	}))
	defer srv.Close()

	sha := sha1Hex(content)
	pack := makeZip(t, map[string]string{
		"modrinth.index.json":    `{"name":"Flow","versionId":"1","files":[{"path":"mods/a.jar","hashes":{"sha1":"` + sha + `"},"fileSize":` + fmt.Sprint(len(content)) + `,"downloads":["` + srv.URL + `/a.jar"]}],"dependencies":{"minecraft":"1.20.1","fabric-loader":"0.15.0"}}`,
		"overrides/config/a.txt": "override",
	})
	m, err := Inspect(pack)
	if err != nil {
		t.Fatalf("Inspect error: %v", err)
	}
	instanceDir := filepath.Join(t.TempDir(), "instance")
	fi := &fakeInstaller{}
	var progress []Progress
	opts := Options{
		InstanceDir: instanceDir,
		Env:         "client",
		Installer:   fi,
		Downloader:  dl.New(2),
		OnProgress: func(p Progress) {
			progress = append(progress, p)
		},
	}
	if err := Install(context.Background(), pack, m, opts); err != nil {
		t.Fatalf("Install error: %v", err)
	}
	call := fi.first()
	if fi.count() != 1 || call.versionID != "1.20.1" || call.loaderID != "fabric" || call.loaderVersion != "0.15.0" {
		t.Fatalf("installer calls = %+v", fi.calls)
	}
	data, err := os.ReadFile(filepath.Join(instanceDir, "mods", "a.jar"))
	if err != nil || string(data) != content {
		t.Fatalf("mods/a.jar = %q, %v", data, err)
	}
	data, err = os.ReadFile(filepath.Join(instanceDir, "config", "a.txt"))
	if err != nil || string(data) != "override" {
		t.Fatalf("config/a.txt = %q, %v", data, err)
	}
	if hits.Load() != 1 {
		t.Fatalf("download hits = %d, want 1", hits.Load())
	}
	steps := map[string]bool{}
	for _, p := range progress {
		steps[p.Step] = true
	}
	for _, want := range []string{"version", "download", "overrides"} {
		if !steps[want] {
			t.Fatalf("progress missing step %q: %+v", want, progress)
		}
	}
	if _, err := os.Stat(filepath.Join(instanceDir, stateFileName)); err != nil {
		t.Fatalf("state file missing: %v", err)
	}

	// 重跑应跳过全部已完成步骤。
	if err := Install(context.Background(), pack, m, opts); err != nil {
		t.Fatalf("second Install error: %v", err)
	}
	if fi.count() != 1 || hits.Load() != 1 {
		t.Fatalf("rerun should skip version/download: installer=%d hits=%d", fi.count(), hits.Load())
	}
}

func TestInstallCurseForgeResolveAndEnvFilter(t *testing.T) {
	const content = "cf-content"
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(content))
	}))
	defer srv.Close()

	pack := makeZip(t, map[string]string{
		"manifest.json":           `{"name":"CF","version":"1","minecraft":{"version":"1.20.1","modLoaders":[{"id":"forge-47.2.0"}]},"files":[{"projectID":123,"fileID":456,"required":true}],"overrides":"overrides"}`,
		"overrides/config/c.toml": "cfg",
	})
	m, err := Inspect(pack)
	if err != nil {
		t.Fatalf("Inspect error: %v", err)
	}
	fi := &fakeInstaller{}
	resolver := &fakeResolver{reply: map[string]struct{ url, sha1 string }{
		"123/456": {url: srv.URL + "/file", sha1: sha1Hex(content)},
	}}
	instanceDir := t.TempDir()
	opts := Options{
		InstanceDir: instanceDir,
		Env:         "client",
		Installer:   fi,
		Resolver:    resolver,
		Downloader:  dl.New(1),
	}
	if err := Install(context.Background(), pack, m, opts); err != nil {
		t.Fatalf("Install error: %v", err)
	}
	if len(resolver.calls) != 1 || resolver.calls[0] != "123/456" {
		t.Fatalf("resolver calls = %v", resolver.calls)
	}
	data, err := os.ReadFile(filepath.Join(instanceDir, "mods", "123-456.jar"))
	if err != nil || string(data) != content {
		t.Fatalf("downloaded file = %q, %v", data, err)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits = %d", hits.Load())
	}
	if call := fi.first(); call.loaderID != "forge" || call.loaderVersion != "47.2.0" {
		t.Fatalf("installer call = %+v", call)
	}
}

func TestInstallEnvFilter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("x"))
	}))
	defer srv.Close()
	sha := sha1Hex("x")
	m := Manifest{
		Format:    FormatModrinth,
		Name:      "Env",
		MCVersion: "1.20.1",
		Files: []FileEntry{
			{Path: "mods/client.jar", URL: srv.URL + "/client.jar", SHA1: sha, Size: 1, Env: "client"},
			{Path: "mods/server.jar", URL: srv.URL + "/server.jar", SHA1: sha, Size: 1, Env: "server"},
		},
	}
	pack := makeZip(t, map[string]string{"readme.txt": "unused"})
	instanceDir := t.TempDir()
	opts := Options{InstanceDir: instanceDir, Env: "server", Installer: &fakeInstaller{}, Downloader: dl.New(1)}
	if err := Install(context.Background(), pack, m, opts); err != nil {
		t.Fatalf("Install error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(instanceDir, "mods", "server.jar")); err != nil {
		t.Fatalf("server.jar should exist: %v", err)
	}
	if _, err := os.Stat(filepath.Join(instanceDir, "mods", "client.jar")); !os.IsNotExist(err) {
		t.Fatalf("client.jar should be filtered, stat err = %v", err)
	}
}

func TestInstallConflictOverwriteAndResume(t *testing.T) {
	const content = "new"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(content))
	}))
	defer srv.Close()
	sha := sha1Hex(content)
	pack := makeZip(t, map[string]string{
		"modrinth.index.json":    `{"name":"Conflict","versionId":"1","files":[{"path":"mods/a.jar","hashes":{"sha1":"` + sha + `"},"fileSize":3,"downloads":["` + srv.URL + `/a.jar"]}],"dependencies":{"minecraft":"1.20.1"}}`,
		"overrides/config/a.txt": "new-override",
	})
	m, err := Inspect(pack)
	if err != nil {
		t.Fatalf("Inspect error: %v", err)
	}
	instanceDir := t.TempDir()
	configPath := filepath.Join(instanceDir, "config", "a.txt")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	fi := &fakeInstaller{}
	opts := Options{InstanceDir: instanceDir, Env: "client", Installer: fi, Downloader: dl.New(1)}
	err = Install(context.Background(), pack, m, opts)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("conflict err = %v, want ErrConflict", err)
	}
	if fi.count() != 1 {
		t.Fatalf("version step should have run once, got %d", fi.count())
	}
	opts.Overwrite = true
	if err := Install(context.Background(), pack, m, opts); err != nil {
		t.Fatalf("overwrite Install error: %v", err)
	}
	data, err := os.ReadFile(configPath)
	if err != nil || string(data) != "new-override" {
		t.Fatalf("overwritten override = %q, %v", data, err)
	}
	if fi.count() != 1 {
		t.Fatalf("resume should skip version step, calls = %d", fi.count())
	}
}

func TestInstallManifestChangedRejectsResume(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("x"))
	}))
	defer srv.Close()
	sha := sha1Hex("x")
	pack := makeZip(t, map[string]string{"readme.txt": "unused"})
	m := Manifest{
		Format:    FormatModrinth,
		Name:      "Changed",
		MCVersion: "1.20.1",
		Files:     []FileEntry{{Path: "mods/a.jar", URL: srv.URL + "/a.jar", SHA1: sha, Size: 1}},
	}
	instanceDir := t.TempDir()
	opts := Options{InstanceDir: instanceDir, Env: "client", Installer: &fakeInstaller{}, Downloader: dl.New(1)}
	if err := Install(context.Background(), pack, m, opts); err != nil {
		t.Fatalf("Install error: %v", err)
	}
	m.MCVersion = "1.19.4"
	if err := Install(context.Background(), pack, m, opts); !errors.Is(err, ErrInvalidPack) {
		t.Fatalf("changed manifest err = %v, want ErrInvalidPack", err)
	}
}

func TestInstallSHA1Mismatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("wrong"))
	}))
	defer srv.Close()
	pack := makeZip(t, map[string]string{"readme.txt": "unused"})
	m := Manifest{
		Format:    FormatModrinth,
		Name:      "BadSHA",
		MCVersion: "1.20.1",
		Files:     []FileEntry{{Path: "mods/a.jar", URL: srv.URL + "/a.jar", SHA1: sha1Hex("right"), Size: 5}},
	}
	instanceDir := t.TempDir()
	opts := Options{InstanceDir: instanceDir, Env: "client", Installer: &fakeInstaller{}, Downloader: dl.New(1)}
	err := Install(context.Background(), pack, m, opts)
	if err == nil {
		t.Fatal("Install should fail on sha1 mismatch")
	}
	if !strings.Contains(err.Error(), "mods/a.jar") {
		t.Fatalf("error should mention target path: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(instanceDir, "mods", "a.jar")); !os.IsNotExist(statErr) {
		t.Fatalf("mismatched file should not be committed, stat err = %v", statErr)
	}
}

func TestInstallCancel(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()
	pack := makeZip(t, map[string]string{"readme.txt": "unused"})
	m := Manifest{
		Format:    FormatModrinth,
		Name:      "Cancel",
		MCVersion: "1.20.1",
		Files:     []FileEntry{{Path: "mods/a.jar", URL: srv.URL + "/a.jar", SHA1: sha1Hex("x"), Size: 1}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-started
		cancel()
	}()
	instanceDir := t.TempDir()
	opts := Options{InstanceDir: instanceDir, Env: "client", Installer: &fakeInstaller{}, Downloader: dl.New(1)}
	err := Install(ctx, pack, m, opts)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel err = %v, want context.Canceled", err)
	}
}
