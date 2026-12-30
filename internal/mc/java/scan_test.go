package java

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"

	"github.com/NoelOrin/kusa/internal/platform"
)

func requireUnixScript(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("伪 java 脚本依赖 POSIX shell，Windows 上跳过")
	}
}

func writeFakeJava(t *testing.T, dir, version string) string {
	t.Helper()
	requireUnixScript(t)
	path := filepath.Join(dir, "bin", "java")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho 'openjdk version \"" + version + "\" 2024-01-01' >&2\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

type fakeSource struct {
	name  string
	paths []string
	err   error
}

func (f fakeSource) Name() string { return f.name }

func (f fakeSource) Discover(context.Context) ([]string, error) {
	return f.paths, f.err
}

type fakeRegistryReader struct {
	paths []string
	err   error
}

func (f fakeRegistryReader) ReadJavaInstalls(context.Context) ([]string, error) {
	return f.paths, f.err
}

func TestDirSourceDiscoversFakeJdkTrees(t *testing.T) {
	root := t.TempDir()
	p17 := writeFakeJava(t, filepath.Join(root, "jdk-17"), "17.0.9")
	p8 := writeFakeJava(t, filepath.Join(root, "jdk-8"), "1.8.0_392")
	mac := writeFakeJava(t, filepath.Join(root, "jdk-21.jdk", "Contents", "Home"), "21.0.1")

	got, err := (DirSource{Roots: []string{root}}).Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{p17, p8, mac}
	sort.Strings(want)
	if len(got) != len(want) {
		t.Fatalf("发现 %d 个，want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestScannerDedupesAndReportsFailures(t *testing.T) {
	root := t.TempDir()
	good := writeFakeJava(t, filepath.Join(root, "jdk-17"), "17.0.9")
	bad := filepath.Join(root, "broken-java")
	if err := os.WriteFile(bad, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	symlink := filepath.Join(root, "java-link")
	if err := os.Symlink(good, symlink); err != nil {
		t.Fatal(err)
	}

	scanner := Scanner{
		Sources: []Source{fakeSource{name: "fake", paths: []string{good, symlink, bad, good}}},
	}
	result, err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Runtimes) != 1 || result.Runtimes[0].Path != good || result.Runtimes[0].MajorVersion != 17 {
		t.Fatalf("Runtimes = %+v", result.Runtimes)
	}
	if len(result.Failures) != 1 || result.Failures[0].Path != bad {
		t.Fatalf("Failures = %+v", result.Failures)
	}
}

func TestScannerContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := (Scanner{Sources: []Source{fakeSource{name: "fake", paths: []string{"/x"}}}}).Scan(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestRegistrySourceUsesReaderAndUnsupported(t *testing.T) {
	root := t.TempDir()
	p := writeFakeJava(t, filepath.Join(root, "jdk"), "17.0.9")
	got, err := (RegistrySource{Reader: fakeRegistryReader{paths: []string{p}}}).Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != p {
		t.Fatalf("got = %v", got)
	}
	_, err = (RegistrySource{Reader: fakeRegistryReader{err: platform.ErrUnsupported}}).Discover(context.Background())
	if !errors.Is(err, platform.ErrUnsupported) {
		t.Fatalf("err = %v, want platform.ErrUnsupported", err)
	}
	// 不可用来源不污染整体扫描。
	result, err := (Scanner{Sources: []Source{
		RegistrySource{Reader: fakeRegistryReader{err: platform.ErrUnsupported}},
		fakeSource{name: "fake", paths: []string{p}},
	}}).Scan(context.Background())
	if err != nil || len(result.Runtimes) != 1 {
		t.Fatalf("Scan = %+v, %v", result, err)
	}
}
