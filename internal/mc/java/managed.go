package java

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ManagedDir 返回数据目录下的托管 Java 安装根目录。
//
// 启动器下载安装的运行时都放在这里，扫描与删除都以此目录为边界。
func ManagedDir(dataDir string) string {
	return filepath.Join(dataDir, "java")
}

// IsManaged 判断 javaPath 是否位于 managedDir 下的托管安装目录内。
func IsManaged(managedDir, javaPath string) bool {
	if strings.TrimSpace(managedDir) == "" || strings.TrimSpace(javaPath) == "" {
		return false
	}
	md, err := filepath.Abs(managedDir)
	if err != nil {
		return false
	}
	jp, err := filepath.Abs(javaPath)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(md, jp)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// RemoveManaged 删除 managedDir 下包含 javaPath 的托管安装目录。
//
// 只允许删除托管目录；无法定位到安装目录（如直接位于托管根目录下）时拒绝，
// 避免误删托管根目录或其他安装。
func RemoveManaged(managedDir, javaPath string) error {
	if !IsManaged(managedDir, javaPath) {
		return fmt.Errorf("java: %q 不在托管目录内，无法删除", javaPath)
	}
	md, err := filepath.Abs(managedDir)
	if err != nil {
		return fmt.Errorf("java: 解析托管目录失败: %w", err)
	}
	jp, err := filepath.Abs(javaPath)
	if err != nil {
		return fmt.Errorf("java: 解析 Java 路径失败: %w", err)
	}
	rel, err := filepath.Rel(md, jp)
	if err != nil {
		return fmt.Errorf("java: 解析托管 Java 相对路径失败: %w", err)
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) < 3 {
		return fmt.Errorf("java: 无法从 %q 定位托管安装目录", javaPath)
	}
	target := filepath.Join(md, parts[0])
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("java: 删除托管 Java %q 失败: %w", target, err)
	}
	return nil
}
