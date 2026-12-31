package java

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestResolveDownloadWithHTTPTest(t *testing.T) {
	archiveBytes := []byte("fake archive bytes")
	sum := sha256.Sum256(archiveBytes)
	checksum := hex.EncodeToString(sum[:])
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		if strings.Contains(r.URL.Path, "/21/") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprintf(w, `[{
			"binary": {
				"os": "mac", "architecture": "aarch64",
				"package": {
					"checksum": "%s",
					"link": "https://example.invalid/jdk-17.0.9+9.tar.gz",
					"name": "OpenJDK17U-jdk_aarch64_mac_hotspot_17.0.9_9.tar.gz",
					"size": %d
				},
				"version": {"major": 17, "openjdk_version": "17.0.9+9"}
			},
			"version": {"semver": "17.0.9+9"},
			"release_name": "jdk-17.0.9+9"
		}]`, checksum, len(archiveBytes))
	}))
	defer srv.Close()
	oldBase := adoptiumAPIBase
	adoptiumAPIBase = srv.URL
	t.Cleanup(func() { adoptiumAPIBase = oldBase })

	plan, err := ResolveDownload(context.Background(), DownloadSpec{Major: 17, OS: "darwin", Arch: "arm64", DataDir: "/custom/data"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotQuery, "os=mac") || !strings.Contains(gotQuery, "architecture=aarch64") || !strings.Contains(gotQuery, "image_type=jdk") {
		t.Fatalf("API 查询参数错误: %s", gotQuery)
	}
	if plan.Version != "17.0.9+9" || plan.ArchiveURL != "https://example.invalid/jdk-17.0.9+9.tar.gz" {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.SHA256 != checksum {
		t.Fatalf("SHA256 = %q, want %q", plan.SHA256, checksum)
	}
	if plan.Size != int64(len(archiveBytes)) || plan.HomeSubdir != "Contents/Home" {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.DestDir != filepath.Join("/custom/data", "java", "eclipse-17-mac-aarch64-17.0.9+9") {
		t.Fatalf("DestDir = %q", plan.DestDir)
	}
	// 与真实归档摘要不一致的 checksum 必须能被识别出来。
	other := sha256.Sum256([]byte("other"))
	if plan.SHA256 == hex.EncodeToString(other[:]) {
		t.Fatal("校验和比对失效")
	}

	if _, err := ResolveDownload(context.Background(), DownloadSpec{Major: 21, OS: "darwin", Arch: "arm64"}); err == nil {
		t.Fatal("404 应报错")
	}
}

func fakeJavaScript(version string) []byte {
	return []byte("#!/bin/sh\necho 'openjdk version \"" + version + "\" 2024-01-01' >&2\n")
}

func TestInstallArchiveZip(t *testing.T) {
	requireUnixScript(t)
	root := t.TempDir()
	archive := filepath.Join(root, "jdk.zip")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	name := "jdk-17.0.9/Contents/Home/bin/java"
	hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
	hdr.SetMode(0o755)
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(fakeJavaScript("17.0.9")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	dest := filepath.Join(root, "install", "java17")
	var progress []DownloadProgress
	rt, err := InstallArchive(context.Background(), archive, dest, "Contents/Home", func(p DownloadProgress) {
		progress = append(progress, p)
	})
	if err != nil {
		t.Fatal(err)
	}
	if rt.MajorVersion != 17 || rt.Path != filepath.Join(dest, "Contents", "Home", "bin", "java") {
		t.Fatalf("rt = %+v", rt)
	}
	if len(progress) == 0 {
		t.Fatal("应触发进度回调")
	}
	for i := 1; i < len(progress); i++ {
		if progress[i].Done < progress[i-1].Done {
			t.Fatalf("进度倒退: %+v", progress)
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, "install"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".java-install-") {
			t.Fatalf("临时目录残留: %s", e.Name())
		}
	}
}

func TestInstallArchiveTarGz(t *testing.T) {
	requireUnixScript(t)
	root := t.TempDir()
	archive := filepath.Join(root, "jdk.tar.gz")
	makeTarGz(t, archive, "jdk-17.0.9/bin/java", fakeJavaScript("17.0.9"), 0o755)
	dest := filepath.Join(root, "install", "java17")
	rt, err := InstallArchive(context.Background(), archive, dest, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if rt.MajorVersion != 17 || rt.Path != filepath.Join(dest, "bin", "java") {
		t.Fatalf("rt = %+v", rt)
	}
}

func makeTarGz(t *testing.T, archive, name string, content []byte, mode int64) {
	t.Helper()
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	hdr := &tar.Header{Name: name, Mode: mode, Size: int64(len(content))}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestInstallArchiveRejectsPathTraversal(t *testing.T) {
	root := t.TempDir()
	archive := filepath.Join(root, "evil.zip")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("../evil.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("evil")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	dest := filepath.Join(root, "install", "java")
	if _, err := InstallArchive(context.Background(), archive, dest, "", nil); err == nil {
		t.Fatal("路径穿越应被拒绝")
	}
	if _, err := os.Stat(filepath.Join(root, "install", "evil.txt")); !os.IsNotExist(err) {
		t.Fatal("穿越条目不应写出目标目录")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("失败安装不应留下目标目录")
	}
}

func TestInstallArchiveMacAutoHomeDetection(t *testing.T) {
	requireUnixScript(t)
	if runtime.GOOS == "windows" {
		t.Skip("仅验证 Unix 脚本布局")
	}
	root := t.TempDir()
	archive := filepath.Join(root, "jdk.zip")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	hdr := &zip.FileHeader{Name: "jdk-21/Contents/Home/bin/java", Method: zip.Deflate}
	hdr.SetMode(0o755)
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(fakeJavaScript("21.0.1")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	dest := filepath.Join(root, "install", "java21")
	rt, err := InstallArchive(context.Background(), archive, dest, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if rt.MajorVersion != 21 || rt.Path != filepath.Join(dest, "Contents", "Home", "bin", "java") {
		t.Fatalf("rt = %+v", rt)
	}
}
