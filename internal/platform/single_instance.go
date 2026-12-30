package platform

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// acquireFileLock 在数据目录下以 PID 锁文件保证单实例，并回收陈旧锁。
func acquireFileLock(_ context.Context, dir, name string) (func() error, error) {
	if err := validateInstanceName(name); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("platform: 创建数据目录 %q: %w", dir, err)
	}
	path := filepath.Join(dir, "kusa-"+name+".lock")
	// 先写好 PID 再原子链接到锁路径，避免并发读取到空锁文件。
	writeTemp := func() (string, error) {
		tmp, err := os.CreateTemp(dir, ".kusa-lock-*")
		if err != nil {
			return "", err
		}
		if _, err := tmp.WriteString(strconv.Itoa(os.Getpid())); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
			return "", err
		}
		if err := tmp.Close(); err != nil {
			_ = os.Remove(tmp.Name())
			return "", err
		}
		return tmp.Name(), nil
	}
	tempPath, err := writeTemp()
	if err != nil {
		return nil, fmt.Errorf("platform: 准备实例锁 %q: %w", path, err)
	}
	defer os.Remove(tempPath)
	if err := os.Link(tempPath, path); os.IsExist(err) {
		if !releaseStaleLock(path) {
			return nil, ErrAlreadyRunning
		}
		err = os.Link(tempPath, path)
	}
	if err != nil {
		return nil, fmt.Errorf("platform: 创建实例锁 %q: %w", path, err)
	}
	pid := strconv.Itoa(os.Getpid())
	return func() error {
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return fmt.Errorf("platform: 读取实例锁 %q: %w", path, err)
		}
		if strings.TrimSpace(string(data)) != pid {
			return fmt.Errorf("platform: 实例锁 %q 已被其他进程接管", path)
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("platform: 释放实例锁 %q: %w", path, err)
		}
		return nil
	}, nil
}

// validateInstanceName 校验单实例名称不含路径分隔符。
func validateInstanceName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "\\/") {
		return fmt.Errorf("platform: 非法单实例名称 %q", name)
	}
	return nil
}

// releaseStaleLock 读取锁文件 PID，若进程已退出则删除陈旧锁并返回 true。
func releaseStaleLock(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 || darwinProcessAlive(pid) {
		return false
	}
	return os.Remove(path) == nil
}
