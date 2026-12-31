package java

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/NoelOrin/kusa/internal/config"
)

func TestManagedDir(t *testing.T) {
	if got := ManagedDir(filepath.Join("data", "kusa")); got != filepath.Join("data", "kusa", "java") {
		t.Fatalf("ManagedDir = %q", got)
	}
}

func TestPickAutoScansManagedAndConfiguredPaths(t *testing.T) {
	root := t.TempDir()
	managed := ManagedDir(filepath.Join(root, "data"))
	managedJava := writeFakeJava(t, filepath.Join(managed, "eclipse-99"), "99.0.1")
	manual := writeFakeJava(t, filepath.Join(root, "manual-100"), "100.0.1")

	// 托管目录中的 Java 参与自动选择；与手动路径并存时取最低满足版本。
	rt, err := Pick(context.Background(), config.Launcher{JavaPaths: []string{manual}}, Requirement{Major: 99}, Options{ManagedDir: managed})
	if err != nil {
		t.Fatalf("Pick 自动选择托管/手动 Java 失败: %v", err)
	}
	if rt.Path != managedJava || rt.MajorVersion != 99 {
		t.Fatalf("Pick = %+v，期望托管 Java %s", rt, managedJava)
	}

	// 没有托管目录时，配置中的手动路径同样参与自动选择。
	rt, err = Pick(context.Background(), config.Launcher{JavaPaths: []string{manual}}, Requirement{Major: 100}, Options{})
	if err != nil || rt.Path != manual {
		t.Fatalf("Pick 手动路径 = %+v, %v，期望 %s", rt, err, manual)
	}
}

func TestOptionsSourcesPutManagedAndManualBeforeDefaults(t *testing.T) {
	root := t.TempDir()
	managed := ManagedDir(filepath.Join(root, "data"))
	managedJava := writeFakeJava(t, filepath.Join(managed, "eclipse-99"), "99.0.1")
	manual := writeFakeJava(t, filepath.Join(root, "manual-100"), "100.0.1")

	sources := Options{ManagedDir: managed, ExtraPaths: []string{manual}}.Sources(nil)
	if len(sources) < 4 {
		t.Fatalf("Sources 数量 = %d，应包含托管、手动与默认来源", len(sources))
	}
	if _, ok := sources[0].(DirSource); !ok {
		t.Fatalf("托管来源应排在最前: %T", sources[0])
	}
	result, err := (Scanner{Sources: sources}).Scan(context.Background())
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	found := map[string]bool{}
	for _, rt := range result.Runtimes {
		found[rt.Path] = true
	}
	if !found[managedJava] || !found[manual] {
		t.Fatalf("扫描结果缺少托管或手动 Java: %+v", result.Runtimes)
	}
}

func TestIsManagedAndRemoveManaged(t *testing.T) {
	root := t.TempDir()
	managed := ManagedDir(root)
	javaPath := writeFakeJava(t, filepath.Join(managed, "eclipse-17"), "17.0.9")
	other := writeFakeJava(t, filepath.Join(root, "other"), "17.0.9")

	if !IsManaged(managed, javaPath) {
		t.Fatal("托管目录内 Java 应判定为托管")
	}
	if IsManaged(managed, other) || IsManaged(managed, filepath.Join(managed, "..")) {
		t.Fatal("托管目录外路径不应判定为托管")
	}
	if IsManaged("", javaPath) {
		t.Fatal("空托管目录不应判定为托管")
	}
	if err := RemoveManaged(managed, other); err == nil {
		t.Fatal("托管目录外 Java 不应允许删除")
	}
	if err := RemoveManaged(managed, filepath.Join(managed, "bin", "java")); err == nil {
		t.Fatal("无法定位安装目录时应拒绝删除")
	}
	if err := RemoveManaged(managed, javaPath); err != nil {
		t.Fatalf("RemoveManaged: %v", err)
	}
	if _, err := os.Stat(filepath.Join(managed, "eclipse-17")); !os.IsNotExist(err) {
		t.Fatalf("安装目录未删除: %v", err)
	}
	if _, err := os.Stat(managed); err != nil {
		t.Fatalf("托管根目录不应被删除: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("托管目录外 Java 不应被删除: %v", err)
	}
}
