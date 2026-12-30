package java

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestParseMajorModern(t *testing.T) {
	cases := map[string]int{
		"17.0.9":    17,
		"21":        21,
		"21.0.1":    21,
		"25-ea":     25,
		"1.8.0_392": 8,
		"1.7.0_80":  7,
	}
	for input, want := range cases {
		got, err := ParseMajor(input)
		if err != nil {
			t.Fatalf("ParseMajor(%q) 出错: %v", input, err)
		}
		if got != want {
			t.Fatalf("ParseMajor(%q) = %d, want %d", input, got, want)
		}
	}
}

func TestParseMajorRejectsGarbage(t *testing.T) {
	if _, err := ParseMajor("abc"); err == nil {
		t.Fatal("非数字版本应报错")
	}
	if _, err := ParseMajor(""); err == nil {
		t.Fatal("空版本应报错")
	}
}

func TestSelectPicksLowestSufficient(t *testing.T) {
	candidates := []Runtime{
		{Path: "/j8", MajorVersion: 8},
		{Path: "/j17", MajorVersion: 17},
		{Path: "/j21", MajorVersion: 21},
	}

	got, err := Select(candidates, 17)
	if err != nil {
		t.Fatal(err)
	}
	if got.Path != "/j17" {
		t.Fatalf("选中 %q，应选 /j17（最低满足）", got.Path)
	}
}

func TestSelectFailsWhenNoneSatisfy(t *testing.T) {
	_, err := Select([]Runtime{{Path: "/j8", MajorVersion: 8}}, 17)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestSelectFailsOnEmpty(t *testing.T) {
	if _, err := Select(nil, 8); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestProbeRealJavaIfUsable(t *testing.T) {
	path, err := exec.LookPath("java")
	if err != nil {
		t.Skip("本机没有 java，跳过")
	}

	rt, err := Probe(context.Background(), path)
	if err != nil {
		// macOS 的 /usr/bin/java 只是占位 stub：没有装 JDK 时执行会失败。
		// 这不是 Probe 的缺陷，跳过即可；装了 JDK 的环境会真正断言。
		t.Skipf("本机 java 不可用（%v），跳过端到端探测", err)
	}
	if rt.MajorVersion < 8 {
		t.Fatalf("主版本 = %d，解析可疑", rt.MajorVersion)
	}
	if rt.Path != path {
		t.Fatalf("Path = %q", rt.Path)
	}
}

func TestProbeReportsMissingBinary(t *testing.T) {
	if _, err := Probe(context.Background(), "/nonexistent/java"); err == nil {
		t.Fatal("不存在的 java 应报错")
	}
}

func TestProbeParsesRuntimeBits(t *testing.T) {
	requireUnixScript(t)
	for _, tc := range []struct {
		name string
		line string
		want int
	}{
		{"64位", "OpenJDK 64-Bit Server VM (build 17.0.9+8)", 64},
		{"32位", "Java HotSpot(TM) 32-Bit Client VM (build 1.8.0_392)", 32},
		{"未知", "OpenJDK Server VM (build 17.0.9)", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "java")
			script := "#!/bin/sh\necho 'openjdk version \"17.0.9\" 2023-10-17' >&2\necho '" + tc.line + "' >&2\n"
			if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			rt, err := Probe(context.Background(), path)
			if err != nil {
				t.Fatalf("Probe: %v", err)
			}
			if rt.Bits != tc.want {
				t.Fatalf("Bits = %d, want %d", rt.Bits, tc.want)
			}
		})
	}
}
