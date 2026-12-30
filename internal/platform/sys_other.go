//go:build !windows

package platform

import "syscall"

// 非 Windows 上 windowsOS 内嵌的系统调用边界，统一返回 ErrUnsupported。

func winDetachSysProcAttr(bool) *syscall.SysProcAttr { return nil }
func winClipboardGet() (string, error)               { return "", ErrUnsupported }
func winClipboardSet(string) error                   { return ErrUnsupported }
func winDiskFree(string) (uint64, error)             { return 0, ErrUnsupported }
func winRegQueryString(string, string, string) (string, error) {
	return "", ErrUnsupported
}
func winRegSubkeys(string, string) ([]string, error) { return nil, ErrUnsupported }
func winDPAPIProtect([]byte) ([]byte, error)         { return nil, ErrUnsupported }
func winDPAPIUnprotect([]byte) ([]byte, error)       { return nil, ErrUnsupported }
func winRecycle(string) error                        { return ErrUnsupported }
func winAcquireMutex(string) (func() error, error)   { return nil, ErrUnsupported }
func winProcessEnvironment(int) ([]string, error)    { return nil, ErrUnsupported }
func winMemoryInfo() (MemoryInfo, error)             { return MemoryInfo{}, ErrUnsupported }
