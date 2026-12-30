package launch

import (
	"strings"
	"testing"
)

func TestBuildMemoryInitialLockAndIPStack(t *testing.T) {
	opts := baseOptions()
	opts.MemoryMB = 4096
	opts.MemoryInitialMB = 1024
	cmd, err := Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cmd.Args, " ")
	if !strings.Contains(joined, "-Xms1024M -Xmx4096M") {
		t.Fatalf("缺少 -Xms/-Xmx: %s", joined)
	}
	opts.LockMemory = true
	opts.IPStack = "ipv4"
	cmd, err = Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	joined = strings.Join(cmd.Args, " ")
	if !strings.Contains(joined, "-Xms4096M -Xmx4096M") || !strings.Contains(joined, "-Djava.net.preferIPv4Stack=true") {
		t.Fatalf("锁定内存/IP 偏好参数错误: %s", joined)
	}
	opts.LockMemory = false
	opts.MemoryInitialMB = 8192
	opts.IPStack = "ipv6"
	cmd, err = Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	joined = strings.Join(cmd.Args, " ")
	if !strings.Contains(joined, "-Xms4096M -Xmx4096M") || !strings.Contains(joined, "-Djava.net.preferIPv6Addresses=true") {
		t.Fatalf("初始内存超过最大值应夹到 Xmx，且 IP 偏好为 ipv6: %s", joined)
	}
}

func TestBuildNoInitialMemoryWhenZero(t *testing.T) {
	cmd, err := Build(baseOptions())
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cmd.Args, " ")
	if strings.Contains(joined, "-Xms") {
		t.Fatalf("未设置初始内存时不应出现 -Xms: %s", joined)
	}
}
