package app

import (
	"strings"
	"testing"
)

func TestUpdateInstallSpecOnMacRunsInstallerScriptInsteadOfDMG(t *testing.T) {
	spec, err := updateInstallSpec("darwin", "/Applications/kusa.app/Contents/MacOS/kusa", 4242, "/tmp/kusa-0.2.0.dmg")
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path == "/tmp/kusa-0.2.0.dmg" {
		t.Fatalf("不得直接执行 dmg: %+v", spec)
	}
	if spec.Path != "/bin/sh" {
		t.Fatalf("macOS 更新应通过安装脚本执行, got %q", spec.Path)
	}
	script := strings.Join(spec.Args, "\n")
	for _, want := range []string{"hdiutil attach", "/Applications/kusa.app", "4242", "/tmp/kusa-0.2.0.dmg"} {
		if !strings.Contains(script, want) {
			t.Fatalf("安装脚本缺少 %q: %s", want, script)
		}
	}
}

func TestUpdateInstallSpecOnMacFallsBackToOpenWhenNotInBundle(t *testing.T) {
	spec, err := updateInstallSpec("darwin", "/usr/local/bin/kusa", 7, "/tmp/kusa-0.2.0.dmg")
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path != "/usr/bin/open" || len(spec.Args) != 1 || spec.Args[0] != "/tmp/kusa-0.2.0.dmg" {
		t.Fatalf("非 bundle 运行时应用 open 打开 dmg, got %+v", spec)
	}
}

func TestUpdateInstallSpecOnWindowsLaunchesInstaller(t *testing.T) {
	spec, err := updateInstallSpec("windows", `C:\Apps\kusa.exe`, 1, `C:\cache\kusa-0.2.0.exe`)
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path != `C:\cache\kusa-0.2.0.exe` {
		t.Fatalf("Windows 应直接启动安装程序, got %+v", spec)
	}
}
