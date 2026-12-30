//go:build darwin

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// darwinDiskFree 用 statfs 查询磁盘可用字节。
func darwinDiskFree(path string) (uint64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, fmt.Errorf("platform: 查询磁盘空间 %q: %w", path, err)
	}
	return stat.Bavail * uint64(stat.Bsize), nil
}

// darwinProcessAlive 判断 PID 对应的进程是否仍存在。
func darwinProcessAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// darwinMemory 用 sysctl 读取物理内存总量，并用轻量的 vm_stat 读取页计数估算可用量。
//
// hw.memsize 是物理总内存；可用量按 free + inactive + speculative 页估算。
// vm_stat 无法读取时保持 AvailableBytes 为 0，由调用方回退到按总内存估算。
func darwinMemory() (MemoryInfo, error) {
	total, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return MemoryInfo{}, fmt.Errorf("platform: 读取物理内存大小失败: %w", err)
	}
	info := MemoryInfo{TotalBytes: total}
	pageSize, err := unix.SysctlUint64("hw.pagesize")
	if err != nil || pageSize == 0 {
		pageSize = uint64(os.Getpagesize())
	}
	if out, err := exec.Command("vm_stat").Output(); err == nil {
		if avail, ok := parseVMStat(string(out), pageSize); ok {
			if avail > total {
				avail = total
			}
			info.AvailableBytes = avail
		}
	}
	return info, nil
}

// parseVMStat 解析 vm_stat 输出中的空闲、非活跃与推测页，估算可用内存。
func parseVMStat(text string, defaultPageSize uint64) (uint64, bool) {
	pageSize := defaultPageSize
	var free, inactive, speculative uint64
	found := false
	read := func(line, label string) (uint64, bool) {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), label)
		if !ok {
			return 0, false
		}
		rest = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(rest), "."))
		v, err := strconv.ParseUint(rest, 10, 64)
		return v, err == nil
	}
	for _, line := range strings.Split(text, "\n") {
		if idx := strings.Index(line, "page size of "); idx >= 0 {
			if fields := strings.Fields(line[idx+len("page size of "):]); len(fields) > 0 {
				if v, err := strconv.ParseUint(fields[0], 10, 64); err == nil && v > 0 {
					pageSize = v
				}
			}
		}
		if v, ok := read(line, "Pages free:"); ok {
			free, found = v, true
		}
		if v, ok := read(line, "Pages inactive:"); ok {
			inactive = v
		}
		if v, ok := read(line, "Pages speculative:"); ok {
			speculative = v
		}
	}
	if !found {
		return 0, false
	}
	return (free + inactive + speculative) * pageSize, true
}
