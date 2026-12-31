package cli

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/platform"
)

func TestRunVersionPrintsVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := Run([]string{"version"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), Version) {
		t.Fatalf("stdout = %q，应包含版本 %s", stdout.String(), Version)
	}
}

func TestRunHelpListsCommands(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := Run([]string{"help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	for _, want := range []string{"version", "info"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("帮助缺少 %q: %s", want, stdout.String())
		}
	}
}

func TestRunUnknownCommandFails(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := Run([]string{"nope"}, &stdout, &stderr); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "nope") {
		t.Fatalf("stderr = %q，应指出未知命令", stderr.String())
	}
}

func TestRunHelpListsSubcommands(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	for _, want := range []string{"modpack", "update", "config"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("帮助缺少 %q: %s", want, stdout.String())
		}
	}
}

func TestRunConfigResetRestoresDefault(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"config", "reset"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "已恢复默认配置") {
		t.Fatalf("stdout = %q", stdout.String())
	}
	dir, err := platform.Current().DataDir()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatalf("读取恢复后的配置: %v", err)
	}
	if cfg.DownloadSource != config.SourceOfficial || cfg.Language != config.LangChinese {
		t.Fatalf("默认配置不符: %+v", cfg)
	}
}

func TestRunConfigShowPrintsJSON(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"config", "show"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "downloadSource") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestRunUpdateCheckReportsNewVersion(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	sum := sha256.Sum256([]byte("update"))
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/feed.json" {
			http.NotFound(w, r)
			return
		}
		_, _ = fmt.Fprintf(w, `{"version":"0.2.0","url":"%s/kusa-0.2.0.zip","sha256":"%x","notes":"修复问题","publishedAt":1700000000}`, srv.URL, sum)
	}))
	defer srv.Close()
	dir, err := platform.Current().DataDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.UpdateFeedURL = srv.URL + "/feed.json"
	if err := config.Save(dir, cfg); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"update", "check"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "发现新版本：0.2.0") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestRunModpackUsageErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"modpack"}, &stdout, &stderr); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "import") {
		t.Fatalf("stderr = %q，应给出用法", stderr.String())
	}
}

func TestRunModpackImportMissingFileFails(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	missing := filepath.Join(t.TempDir(), "missing.zip")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"modpack", "import", missing}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit = %d, want 1; stderr=%s", code, stderr.String())
	}
	if stderr.Len() == 0 {
		t.Fatal("失败时应在 stderr 给出原因")
	}
}

func TestRunInfoReportsEnvironment(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := Run([]string{"info"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%s", code, stderr.String())
	}
	for _, want := range []string{"版本", "平台", "游戏目录"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("info 输出缺少 %q: %s", want, stdout.String())
		}
	}
}
