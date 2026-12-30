package platform

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestParseEnvProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:8080")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:8443")
	t.Setenv("ALL_PROXY", "socks5://127.0.0.1:1080")
	t.Setenv("NO_PROXY", "localhost,127.0.0.1")

	got := parseEnvProxy()
	want := ProxyInfo{
		HTTP:   "http://127.0.0.1:8080",
		HTTPS:  "http://127.0.0.1:8443",
		SOCKS:  "socks5://127.0.0.1:1080",
		Bypass: []string{"localhost", "127.0.0.1"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseEnvProxy() = %+v, want %+v", got, want)
	}
}

func TestParseWindowsProxy(t *testing.T) {
	got := parseWindowsProxy("1", "http=127.0.0.1:8080;https=127.0.0.1:8443;socks=127.0.0.1:1080", "localhost;*.local")
	want := ProxyInfo{
		HTTP:   "127.0.0.1:8080",
		HTTPS:  "127.0.0.1:8443",
		SOCKS:  "127.0.0.1:1080",
		Bypass: []string{"localhost", "*.local"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseWindowsProxy() = %+v, want %+v", got, want)
	}
	if got := parseWindowsProxy("0", "http=127.0.0.1:8080", ""); !proxyInfoEmpty(got) {
		t.Fatalf("ProxyEnable=0 应返回空代理，得到 %+v", got)
	}
	if got := parseWindowsProxy("1", "127.0.0.1:8080", ""); got.HTTP != "127.0.0.1:8080" {
		t.Fatalf("单一 ProxyServer 应作为 http 代理，得到 %+v", got)
	}
}

func TestParseScutilProxy(t *testing.T) {
	text := strings.Join([]string{
		"HTTPEnable : 1",
		"HTTPProxy : 127.0.0.1",
		"HTTPPort : 8080",
		"HTTPSEnable : 1",
		"HTTPSProxy : \"127.0.0.2\"",
		"HTTPSPort : 8443",
		"SOCKSEnable : 0",
		"SOCKSProxy : 127.0.0.3",
		"SOCKSPort : 1080",
	}, "\n")
	got := parseScutilProxy(text)
	want := ProxyInfo{HTTP: "127.0.0.1:8080", HTTPS: "127.0.0.2:8443"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseScutilProxy() = %+v, want %+v", got, want)
	}
}

func TestParseCodesignInfo(t *testing.T) {
	text := strings.Join([]string{
		"Executable=/Applications/My Game.app/Contents/MacOS/My Game",
		"Identifier=com.example.mygame",
		"TeamIdentifier=ABCDE12345",
		"Authority=Developer ID Application: Example Inc (ABCDE12345)",
		"Signature=cmdline",
	}, "\n")
	got := parseCodesignInfo(text)
	if got.TeamID != "ABCDE12345" || got.Authority != "Developer ID Application: Example Inc (ABCDE12345)" {
		t.Fatalf("parseCodesignInfo() = %+v", got)
	}
	if got := parseCodesignInfo("Identifier=com.example"); got != (SignatureInfo{}) {
		t.Fatalf("缺少签名信息时应返回零值，得到 %+v", got)
	}
}

func TestDiskFreeTempDir(t *testing.T) {
	free, err := Current().DiskFree(t.TempDir())
	if err != nil {
		t.Fatalf("DiskFree() err = %v", err)
	}
	if free == 0 {
		t.Fatal("DiskFree() 应返回正数")
	}
}

func TestHardwareOnDarwin(t *testing.T) {
	if Current().Name() != "darwin" {
		t.Skip("仅 macOS 运行 sysctl/system_profiler 真机检查")
	}
	info, err := (darwinOS{}).Hardware(context.Background())
	if err != nil {
		t.Fatalf("Hardware() err = %v", err)
	}
	if info.Cores <= 0 || info.MemoryBytes == 0 {
		t.Fatalf("Hardware() = %+v, 期望核心数与内存大于 0", info)
	}
}

func TestMemoryOnCurrentPlatform(t *testing.T) {
	if Current().Name() != "darwin" {
		t.Skip("仅 macOS 运行 sysctl 真机检查")
	}
	info, err := Current().Memory(context.Background())
	if err != nil {
		t.Fatalf("Memory() err = %v", err)
	}
	if info.TotalBytes == 0 {
		t.Fatalf("Memory() = %+v, 期望总内存大于 0", info)
	}
	if info.AvailableBytes > info.TotalBytes {
		t.Fatalf("Memory() = %+v, 可用内存不应超过总内存", info)
	}
}

func TestParseVMStat(t *testing.T) {
	sample := "Mach Virtual Memory Statistics: (page size of 16384 bytes)\n" +
		"Pages free:                               100.\n" +
		"Pages active:                             999.\n" +
		"Pages inactive:                           200.\n" +
		"Pages speculative:                         50.\n"
	got, ok := parseVMStat(sample, 4096)
	if !ok {
		t.Fatal("parseVMStat 应成功")
	}
	if want := uint64(350 * 16384); got != want {
		t.Fatalf("parseVMStat = %d, want %d", got, want)
	}
	if _, ok := parseVMStat("no data", 4096); ok {
		t.Fatal("空输出应失败")
	}
}

func TestProxyOnCurrentPlatform(t *testing.T) {
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("ALL_PROXY", "")
	t.Setenv("NO_PROXY", "")
	info, err := Current().Proxy()
	if err != nil {
		t.Fatalf("Proxy() err = %v", err)
	}
	_ = info
}
