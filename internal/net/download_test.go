package net

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func sha1Hex(b []byte) string {
	h := sha1.Sum(b)
	return hex.EncodeToString(h[:])
}

func TestDownloadWritesFile(t *testing.T) {
	body := []byte("hello minecraft")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "sub", "a.txt")
	d := New(1)

	err := d.Download(context.Background(), Task{URL: srv.URL, Dest: dest, SHA1: sha1Hex(body)})
	if err != nil {
		t.Fatalf("Download() 出错: %v", err)
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(body) {
		t.Fatalf("内容 = %q", got)
	}
}

func TestDownloadRejectsBadChecksum(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("actual"))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "a.txt")
	err := New(1).Download(context.Background(), Task{URL: srv.URL, Dest: dest, SHA1: sha1Hex([]byte("expected"))})

	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("err = %v, want ErrChecksumMismatch", err)
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatal("校验失败不应留下文件")
	}
}

func TestDownloadFallsBackToMirror(t *testing.T) {
	body := []byte("from mirror")
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer mirror.Close()

	dest := filepath.Join(t.TempDir(), "a.txt")
	// 主地址不可达（关闭的端口），应回退到镜像。
	dead := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	deadURL := dead.URL
	dead.Close()

	err := New(1).Download(context.Background(), Task{
		URL:     deadURL,
		Mirrors: []string{mirror.URL},
		Dest:    dest,
		SHA1:    sha1Hex(body),
	})
	if err != nil {
		t.Fatalf("应回退到镜像，却报错: %v", err)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != string(body) {
		t.Fatalf("内容 = %q", got)
	}
}

func TestDownloadSkipsExistingValidFile(t *testing.T) {
	body := []byte("cached")
	dest := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(dest, body, 0o644); err != nil {
		t.Fatal(err)
	}

	// 服务器一旦被请求就失败，用来证明没有发起网络调用。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("已存在且校验通过时不应发起请求")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	if err := New(1).Download(context.Background(), Task{URL: srv.URL, Dest: dest, SHA1: sha1Hex(body)}); err != nil {
		t.Fatalf("应跳过下载: %v", err)
	}
}

func TestDownloadRedownloadsWhenChecksumDiffers(t *testing.T) {
	body := []byte("fresh")
	dest := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(dest, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	if err := New(1).Download(context.Background(), Task{URL: srv.URL, Dest: dest, SHA1: sha1Hex(body)}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != string(body) {
		t.Fatalf("内容 = %q, want fresh", got)
	}
}

func TestDownloadRejectsWrongSize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("short"))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "a.txt")
	if err := New(1).Download(context.Background(), Task{URL: srv.URL, Dest: dest, Size: 999}); err == nil {
		t.Fatal("长度不符应报错")
	}
}

func TestDownloadReportsHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "a.txt")
	if err := New(1).Download(context.Background(), Task{URL: srv.URL, Dest: dest}); err == nil {
		t.Fatal("404 应报错")
	}
}

func TestDownloadRequiresDest(t *testing.T) {
	if err := New(1).Download(context.Background(), Task{URL: "http://x"}); err == nil {
		t.Fatal("缺目标路径应报错")
	}
}

func TestNewClampsConcurrency(t *testing.T) {
	if got := New(0).Concurrency; got != 1 {
		t.Fatalf("Concurrency = %d, want 1", got)
	}
	if got := New(-5).Concurrency; got != 1 {
		t.Fatalf("Concurrency = %d, want 1", got)
	}
}
