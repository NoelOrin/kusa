package install

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/mc/version"
	dl "github.com/NoelOrin/kusa/internal/net"
)

func sha1Hex(b []byte) string {
	h := sha1.Sum(b)
	return hex.EncodeToString(h[:])
}

// makeZip 构造一个含指定文本文件的 zip 字节流。
func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExecuteDownloadsAndExtractsNatives(t *testing.T) {
	jar := makeZip(t, map[string]string{
		"libfoo.dylib":         "native-bytes",
		"META-INF/MANIFEST.MF": "ignored",
	})

	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write(jar)
	}))
	defer srv.Close()

	root := t.TempDir()
	layout := Layout{Root: root, VersionID: "1.20.4"}
	nativeDest := filepath.Join(root, "libraries", "org", "lwjgl", "lwjgl", "3.3.1", "lwjgl-3.3.1-natives.jar")

	plan := Plan{
		Layout:  layout,
		Tasks:   []dl.Task{{URL: srv.URL, Dest: nativeDest, SHA1: sha1Hex(jar)}},
		Natives: []Native{{JarPath: nativeDest, Exclude: []string{"META-INF"}}},
	}

	var last Progress
	err := Execute(context.Background(), plan, dl.New(2), func(p Progress) { last = p })
	if err != nil {
		t.Fatalf("Execute() 出错: %v", err)
	}

	if last.Done != 1 || last.Total != 1 {
		t.Fatalf("进度 = %+v", last)
	}

	extracted := filepath.Join(root, "versions", "1.20.4", "natives", "libfoo.dylib")
	body, err := os.ReadFile(extracted)
	if err != nil {
		t.Fatalf("native 未解压: %v", err)
	}
	if string(body) != "native-bytes" {
		t.Fatalf("内容 = %q", body)
	}

	if _, err := os.Stat(filepath.Join(root, "versions", "1.20.4", "natives", "META-INF")); !os.IsNotExist(err) {
		t.Fatal("exclude 的条目不应被解压")
	}
}

func TestExecuteReportsDownloadFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	plan := Plan{
		Layout: Layout{Root: t.TempDir(), VersionID: "x"},
		Tasks:  []dl.Task{{URL: srv.URL, Dest: filepath.Join(t.TempDir(), "a.bin")}},
	}
	if err := Execute(context.Background(), plan, dl.New(1), nil); err == nil {
		t.Fatal("下载失败应返回错误")
	}
}

func TestExtractRejectsPathTraversal(t *testing.T) {
	jar := makeZip(t, map[string]string{"../escape.txt": "bad"})

	dir := t.TempDir()
	jarPath := filepath.Join(dir, "evil.jar")
	if err := os.WriteFile(jarPath, jar, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := extractNative(Native{JarPath: jarPath}, filepath.Join(dir, "out")); err == nil {
		t.Fatal("路径穿越条目应被拒绝")
	}
}

func TestBuildProducesPlanWithClientAndLibraries(t *testing.T) {
	m := version.Manifest{
		ID: "1.20.4",
		Downloads: version.Downloads{
			Client: &version.Artifact{URL: "https://example/client.jar", SHA1: "c"},
		},
		Libraries: []version.Library{
			{Name: "com.example:lib:1.0", Downloads: &version.LibraryDownloads{Artifact: &version.Artifact{URL: "https://example/lib.jar"}}},
		},
	}

	plan, err := Build(m, Layout{Root: "/g", VersionID: "1.20.4"}, version.Environment{OS: "darwin", Arch: "arm64"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Tasks) != 2 {
		t.Fatalf("任务数 = %d, want 2", len(plan.Tasks))
	}
}

func TestExecuteSkipsRewritingUpToDateNatives(t *testing.T) {
	jar := makeZip(t, map[string]string{"libfoo.dylib": "native-bytes"})
	dir := t.TempDir()
	jarPath := filepath.Join(dir, "natives.jar")
	if err := os.WriteFile(jarPath, jar, 0o644); err != nil {
		t.Fatal(err)
	}
	destDir := filepath.Join(dir, "natives")
	if err := extractNative(Native{JarPath: jarPath}, destDir); err != nil {
		t.Fatal(err)
	}
	extracted := filepath.Join(destDir, "libfoo.dylib")

	// 已解压文件与 jar 条目大小一致且不早于 jar：再次解压应跳过，不重写磁盘。
	if err := os.WriteFile(extracted, []byte("other-bytes!"), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(extracted, future, future); err != nil {
		t.Fatal(err)
	}
	if err := extractNative(Native{JarPath: jarPath}, destDir); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(extracted)
	if err != nil || string(body) != "other-bytes!" {
		t.Fatalf("已是最新的 native 不应被重写: %q err=%v", body, err)
	}

	// 已解压文件早于 jar（jar 被替换或重新下载）时应重新解压覆盖。
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(extracted, past, past); err != nil {
		t.Fatal(err)
	}
	if err := extractNative(Native{JarPath: jarPath}, destDir); err != nil {
		t.Fatal(err)
	}
	body, err = os.ReadFile(extracted)
	if err != nil || string(body) != "native-bytes" {
		t.Fatalf("过期的 native 应重新解压: %q err=%v", body, err)
	}
}
