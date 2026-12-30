package platform

import (
	"context"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestDetachEnvMergeAndHideWindow(t *testing.T) {
	spec := ProcessSpec{Env: []string{"KUSA_DETACH_TEST=1"}, HideWindow: true}
	if runtime.GOOS == "windows" {
		spec.Path = "cmd"
		spec.Args = []string{"/c", "exit", "0"}
	} else {
		spec.Path = "/bin/sh"
		spec.Args = []string{"-c", "test \"$KUSA_DETACH_TEST\" = 1"}
	}
	if err := detach(context.Background(), spec); err != nil {
		t.Fatalf("detach() err = %v", err)
	}
}

func TestLaunchScript(t *testing.T) {
	spec := ScriptSpec{Target: "/opt/java/bin/java", Args: []string{"-Xmx2G", "-jar", "a b.jar"}, WorkingDir: "/tmp/game dir"}
	script, err := Current().LaunchScript(context.Background(), spec)
	if err != nil {
		t.Fatalf("LaunchScript() err = %v", err)
	}
	if !strings.Contains(script, spec.Target) || !strings.Contains(script, spec.WorkingDir) {
		t.Fatalf("脚本缺少目标或工作目录: %q", script)
	}
	if runtime.GOOS == "darwin" {
		if !strings.HasPrefix(script, "#!/bin/sh") || !strings.Contains(script, "'a b.jar'") {
			t.Fatalf("macOS 脚本格式不正确: %q", script)
		}
	}
	if runtime.GOOS == "windows" {
		if !strings.Contains(script, "@echo off") || !strings.Contains(script, "\"a b.jar\"") {
			t.Fatalf("Windows 脚本格式不正确: %q", script)
		}
	}
}

func TestEnvironmentOfCurrentProcess(t *testing.T) {
	env, err := Current().Environment(context.Background(), os.Getpid())
	if err != nil {
		t.Fatalf("Environment() err = %v", err)
	}
	joined := strings.Join(env, "\n")
	if !strings.Contains(joined, "PATH=") && !strings.Contains(joined, "Path=") {
		t.Fatalf("Environment() 未包含 PATH: %v", env)
	}
}

func TestCleanupNonexistentProcess(t *testing.T) {
	if err := Current().Cleanup(context.Background(), "kusa-no-such-process-9f8e7d"); err != nil {
		t.Fatalf("Cleanup() err = %v", err)
	}
}

func TestParseProcessEnvironment(t *testing.T) {
	text := "/bin/ps -p 1 -o command= PATH=/usr/bin:/bin KUSA_KEY=value=with=equals SIMPLE=1\n"
	got := parseProcessEnvironment(text)
	if len(got) != 3 || got[0] != "PATH=/usr/bin:/bin" || got[1] != "KUSA_KEY=value=with=equals" || got[2] != "SIMPLE=1" {
		t.Fatalf("parseProcessEnvironment() = %v", got)
	}
}
