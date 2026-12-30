//go:build !darwin

package platform

// 非 macOS 上 darwinOS 内嵌的系统调用边界，统一返回 ErrUnsupported。

func darwinDiskFree(string) (uint64, error) { return 0, ErrUnsupported }
func darwinProcessAlive(int) bool           { return false }
func darwinMemory() (MemoryInfo, error)     { return MemoryInfo{}, ErrUnsupported }
