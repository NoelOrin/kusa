package launch

import (
	"context"
	"strings"
	"testing"
)

func TestStartCapturesOutput(t *testing.T) {
	if testing.Short() {
		t.Skip("跳过真实子进程")
	}

	var lines []string
	cmd := Command{
		Path: "/bin/sh",
		Args: []string{"-c", "echo hello; echo oops 1>&2"},
	}

	p, err := Start(context.Background(), cmd, "", nil, func(line string) {
		lines = append(lines, line)
	})
	if err != nil {
		t.Fatalf("Start() 出错: %v", err)
	}
	if err := p.Wait(); err != nil {
		t.Fatalf("Wait() 出错: %v", err)
	}

	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "hello") {
		t.Fatalf("未捕获 stdout: %v", lines)
	}
	if !strings.Contains(joined, "oops") {
		t.Fatalf("未捕获 stderr: %v", lines)
	}
}

func TestStartReportsNonZeroExit(t *testing.T) {
	if testing.Short() {
		t.Skip("跳过真实子进程")
	}

	cmd := Command{Path: "/bin/sh", Args: []string{"-c", "exit 3"}}
	p, err := Start(context.Background(), cmd, "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Wait(); err == nil {
		t.Fatal("非零退出码应报错")
	}
}

func TestStartRequiresPath(t *testing.T) {
	if _, err := Start(context.Background(), Command{}, "", nil, nil); err == nil {
		t.Fatal("缺可执行路径应报错")
	}
}

func TestStartReportsMissingBinary(t *testing.T) {
	cmd := Command{Path: "/nonexistent/binary"}
	if _, err := Start(context.Background(), cmd, "", nil, nil); err == nil {
		t.Fatal("不存在的程序应报错")
	}
}
