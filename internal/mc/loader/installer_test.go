package loader

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeTestScript(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-java.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+content+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRunInstallerSuccess(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "versions", "neoforge-1", "neoforge-1.json")
	script := writeTestScript(t, strings.Join([]string{
		"mkdir -p '" + filepath.Dir(manifest) + "'",
		"printf '%s' '{\"id\":\"neoforge-1\",\"mainClass\":\"net.neoforged.Main\"}' > '" + manifest + "'",
		"exit 0",
	}, "\n"))
	step := InstallerStep{
		Jar:            Artifact{Dest: filepath.Join(dir, "neoforge-installer.jar")},
		Args:           []string{"--installClient", dir},
		WorkDir:        dir,
		ExpectManifest: manifest,
	}
	data, err := RunInstaller(context.Background(), step, script)
	if err != nil {
		t.Fatal(err)
	}
	var manifestDoc map[string]any
	if err := json.Unmarshal(data, &manifestDoc); err != nil {
		t.Fatal(err)
	}
	if manifestDoc["id"] != "neoforge-1" {
		t.Fatalf("manifest = %v", manifestDoc)
	}
	if _, err := os.Stat(manifest); err != nil {
		t.Fatalf("生成的清单应保留: %v", err)
	}
}

func TestRunInstallerNonZeroExit(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "versions", "neoforge-1", "neoforge-1.json")
	script := writeTestScript(t, strings.Join([]string{
		"mkdir -p '" + filepath.Dir(manifest) + "'",
		"printf 'partial' > '" + manifest + "'",
		"echo 'boom failure line' >&2",
		"exit 3",
	}, "\n"))
	step := InstallerStep{Jar: Artifact{Dest: filepath.Join(dir, "installer.jar")}, WorkDir: dir, ExpectManifest: manifest}
	_, err := RunInstaller(context.Background(), step, script)
	if !errors.Is(err, ErrInstallerFailed) {
		t.Fatalf("应返回 ErrInstallerFailed, got %v", err)
	}
	if !strings.Contains(err.Error(), "boom failure line") {
		t.Fatalf("错误应包含输出尾部: %v", err)
	}
	if _, statErr := os.Stat(manifest); !os.IsNotExist(statErr) {
		t.Fatalf("半成品清单应被删除: %v", statErr)
	}
}

func TestRunInstallerCancel(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "versions", "neoforge-1", "neoforge-1.json")
	script := writeTestScript(t, strings.Join([]string{
		"mkdir -p '" + filepath.Dir(manifest) + "'",
		"printf 'partial' > '" + manifest + "'",
		"sleep 5",
	}, "\n"))
	step := InstallerStep{Jar: Artifact{Dest: filepath.Join(dir, "installer.jar")}, WorkDir: dir, ExpectManifest: manifest}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := RunInstaller(ctx, step, script)
	elapsed := time.Since(start)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("应返回 context.DeadlineExceeded, got %v", err)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("取消应立即杀掉子进程，耗时 %v", elapsed)
	}
	if _, statErr := os.Stat(manifest); !os.IsNotExist(statErr) {
		t.Fatalf("取消后半成品清单应被删除: %v", statErr)
	}
}

func TestRunInstallerKeepsPreExistingManifestOnFailure(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "version.json")
	if err := os.WriteFile(manifest, []byte(`{"id":"old","mainClass":"m"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	script := writeTestScript(t, "exit 1")
	step := InstallerStep{Jar: Artifact{Dest: filepath.Join(dir, "installer.jar")}, WorkDir: dir, ExpectManifest: manifest}
	_, err := RunInstaller(context.Background(), step, script)
	if !errors.Is(err, ErrInstallerFailed) {
		t.Fatalf("应返回 ErrInstallerFailed, got %v", err)
	}
	data, readErr := os.ReadFile(manifest)
	if readErr != nil {
		t.Fatalf("既有清单不应被删除: %v", readErr)
	}
	if string(data) != `{"id":"old","mainClass":"m"}` {
		t.Fatalf("既有清单被修改: %s", data)
	}
}

func TestRunInstallerInvalidGeneratedManifest(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "version.json")
	script := writeTestScript(t, strings.Join([]string{
		"printf '%s' '{\"id\":\"x\"}' > '" + manifest + "'",
		"exit 0",
	}, "\n"))
	step := InstallerStep{Jar: Artifact{Dest: filepath.Join(dir, "installer.jar")}, WorkDir: dir, ExpectManifest: manifest}
	_, err := RunInstaller(context.Background(), step, script)
	if !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("缺少 mainClass 应返回 ErrInvalidProfile, got %v", err)
	}
	if _, statErr := os.Stat(manifest); !os.IsNotExist(statErr) {
		t.Fatalf("非法清单应被删除: %v", statErr)
	}
}

func TestRunInstallerMissingJavaPath(t *testing.T) {
	_, err := RunInstaller(context.Background(), InstallerStep{}, "")
	if !errors.Is(err, ErrInstallerFailed) {
		t.Fatalf("缺少 Java 路径应返回 ErrInstallerFailed, got %v", err)
	}
}
