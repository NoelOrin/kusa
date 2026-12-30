package launch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStackCommandPrefersJstackThenJcmd(t *testing.T) {
	dir := t.TempDir()
	java := filepath.Join(dir, "bin", "java")
	if err := os.MkdirAll(filepath.Dir(java), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(java, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// 只有 java 时找不到 jstack/jcmd 会因 PATH 可能有系统安装而不稳定，至少断言返回非空或错误。
	if tool, args, err := stackCommand(java, 123, "darwin"); err == nil {
		if tool == "" || len(args) == 0 {
			t.Fatalf("stackCommand = %q %v", tool, args)
		}
	}
	jstack := filepath.Join(filepath.Dir(java), "jstack")
	if err := os.WriteFile(jstack, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	tool, args, err := stackCommand(java, 123, "darwin")
	if err != nil {
		t.Fatalf("stackCommand: %v", err)
	}
	if tool != jstack || len(args) != 2 || args[0] != "-l" || args[1] != "123" {
		t.Fatalf("stackCommand = %q %v", tool, args)
	}
	os.Remove(jstack)
	jcmd := filepath.Join(filepath.Dir(java), "jcmd")
	if err := os.WriteFile(jcmd, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	tool, args, err = stackCommand(java, 123, "darwin")
	if err != nil {
		t.Fatalf("stackCommand jcmd: %v", err)
	}
	if tool != jcmd || len(args) != 2 || args[0] != "123" || args[1] != "Thread.print" {
		t.Fatalf("stackCommand jcmd = %q %v", tool, args)
	}
}
