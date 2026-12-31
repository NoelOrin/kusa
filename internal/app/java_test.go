package app

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/ui"
)

// ReadJavaInstalls 让测试平台不访问真实系统注册表。
func (f *fakeOS) ReadJavaInstalls(context.Context) ([]string, error) { return nil, nil }

func writeAppFakeJava(t *testing.T, path, version string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("使用 shell 脚本模拟 java")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho 'openjdk version \"" + version + "\" 2024-01-01' >&2\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func findJavaView(views []ui.JavaView, path string) (ui.JavaView, bool) {
	for _, v := range views {
		if v.Path == path {
			return v, true
		}
	}
	return ui.JavaView{}, false
}

func TestJavaManagementAddRemoveAndSource(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	managedPath := writeAppFakeJava(t, filepath.Join(a.JavaDir, "eclipse-99", "bin", "java"), "99.0.1")
	manualPath := writeAppFakeJava(t, filepath.Join(t.TempDir(), "manual-100", "bin", "java"), "100.0.1")
	ctx := context.Background()

	views, err := a.cmdListJava(ctx)
	if err != nil {
		t.Fatalf("cmdListJava: %v", err)
	}
	mv, ok := findJavaView(views, managedPath)
	if !ok || mv.Source != ui.JavaSourceManaged || mv.Major != 99 {
		t.Fatalf("托管 Java 未按托管来源列出: %+v (ok=%v)", mv, ok)
	}
	if _, ok := findJavaView(views, manualPath); ok {
		t.Fatal("未添加的手动 Java 不应出现在列表")
	}

	added, err := a.cmdAddJava(ctx, manualPath)
	if err != nil {
		t.Fatalf("cmdAddJava: %v", err)
	}
	if added.Source != ui.JavaSourceManual || added.Major != 100 {
		t.Fatalf("手动添加视图 = %+v", added)
	}
	// 重复添加应幂等，不产生重复配置项。
	if _, err := a.cmdAddJava(ctx, manualPath); err != nil {
		t.Fatalf("重复 cmdAddJava: %v", err)
	}
	if len(a.configSnapshot().JavaPaths) != 1 {
		t.Fatalf("JavaPaths = %+v", a.configSnapshot().JavaPaths)
	}
	if _, err := a.cmdAddJava(ctx, filepath.Dir(manualPath)); err == nil {
		t.Fatal("添加目录应报错")
	}
	if _, err := a.cmdAddJava(ctx, ""); err == nil {
		t.Fatal("空路径应报错")
	}

	views, err = a.cmdListJava(ctx)
	if err != nil {
		t.Fatalf("cmdListJava: %v", err)
	}
	mv, ok = findJavaView(views, manualPath)
	if !ok || mv.Source != ui.JavaSourceManual {
		t.Fatalf("手动 Java 未按手动来源列出: %+v (ok=%v)", mv, ok)
	}

	// 设为全局默认后删除托管 Java：目录、默认路径与持久化配置都应清理。
	view := settingsViewFromConfig(a.configSnapshot())
	view.JavaPath = managedPath
	if err := a.cmdSaveSettings(ctx, view); err != nil {
		t.Fatalf("cmdSaveSettings: %v", err)
	}
	if err := a.cmdRemoveJava(ctx, managedPath); err != nil {
		t.Fatalf("cmdRemoveJava(managed): %v", err)
	}
	if _, err := os.Stat(filepath.Join(a.JavaDir, "eclipse-99")); !os.IsNotExist(err) {
		t.Fatalf("托管安装目录未删除: %v", err)
	}
	persisted, err := config.Load(a.DataDir)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if persisted.JavaPath != "" {
		t.Fatalf("删除托管 Java 后默认路径应清空: %q", persisted.JavaPath)
	}
	if len(persisted.JavaPaths) != 1 || persisted.JavaPaths[0] != manualPath {
		t.Fatalf("删除托管 Java 不应影响手动条目: %+v", persisted.JavaPaths)
	}

	// 系统 Java 不允许经管理命令删除；手动条目只移除登记，不删除磁盘文件。
	if err := a.cmdRemoveJava(ctx, "/usr/bin/java"); err == nil || !strings.Contains(err.Error(), "只能删除") {
		t.Fatalf("移除未登记 Java 应报错: %v", err)
	}
	if err := a.cmdRemoveJava(ctx, manualPath); err != nil {
		t.Fatalf("cmdRemoveJava(manual): %v", err)
	}
	if _, err := os.Stat(manualPath); err != nil {
		t.Fatalf("移除手动条目不应删除磁盘文件: %v", err)
	}
	if len(a.configSnapshot().JavaPaths) != 0 {
		t.Fatalf("移除后 JavaPaths = %+v", a.configSnapshot().JavaPaths)
	}
}
