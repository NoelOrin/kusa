package mods

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Path 校验 mod 文件名并返回它在 modsDir 下的路径。
//
// 文件名必须是单层 basename 且以 .jar 或 .jar.disabled 结尾，拒绝路径分隔符，
// 避免用户输入把操作带出 mods 目录。
func Path(modsDir, fileName string) (string, error) {
	if fileName == "" || filepath.Base(fileName) != fileName || strings.ContainsAny(fileName, `/\`) {
		return "", fmt.Errorf("mods: mod 文件名非法: %q", fileName)
	}
	lower := strings.ToLower(fileName)
	if !strings.HasSuffix(lower, ".jar") && !strings.HasSuffix(lower, ".jar.disabled") {
		return "", fmt.Errorf("mods: 非 mod 文件 %q: %w", fileName, ErrNotAMod)
	}
	return filepath.Join(modsDir, fileName), nil
}

// Import 校验本地 jar 并复制到 modsDir，返回落盘后的元数据。
//
// 先解析源文件确认是合法 mod，再经临时文件原子改名；目标同名时返回 os.ErrExist。
func Import(ctx context.Context, src, modsDir string) (ModInfo, error) {
	if err := ctx.Err(); err != nil {
		return ModInfo{}, fmt.Errorf("mods: 导入已取消: %w", err)
	}
	info, err := os.Stat(src)
	if err != nil {
		return ModInfo{}, fmt.Errorf("mods: 检查来源 %s 失败: %w", src, err)
	}
	if !info.Mode().IsRegular() {
		return ModInfo{}, fmt.Errorf("mods: 来源不是文件 %s: %w", src, ErrNotAMod)
	}
	name := filepath.Base(src)
	if !strings.HasSuffix(strings.ToLower(name), ".jar") {
		return ModInfo{}, fmt.Errorf("mods: 只支持 .jar 文件 %q: %w", name, ErrNotAMod)
	}
	if _, err := ParseJar(ctx, src); err != nil {
		return ModInfo{}, err
	}
	if err := os.MkdirAll(modsDir, 0o755); err != nil {
		return ModInfo{}, fmt.Errorf("mods: 创建 mod 目录失败: %w", err)
	}
	target := filepath.Join(modsDir, name)
	if _, err := os.Stat(target); err == nil {
		return ModInfo{}, fmt.Errorf("mods: 目标文件已存在: %s: %w", target, os.ErrExist)
	} else if !os.IsNotExist(err) {
		return ModInfo{}, fmt.Errorf("mods: 检查目标 %s 失败: %w", target, err)
	}
	tmp, err := os.CreateTemp(modsDir, "."+name+".*.part")
	if err != nil {
		return ModInfo{}, fmt.Errorf("mods: 创建临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	srcFile, err := os.Open(src)
	if err != nil {
		tmp.Close()
		cleanup()
		return ModInfo{}, fmt.Errorf("mods: 打开来源 %s 失败: %w", src, err)
	}
	_, copyErr := io.Copy(tmp, srcFile)
	srcFile.Close()
	if copyErr != nil {
		tmp.Close()
		cleanup()
		return ModInfo{}, fmt.Errorf("mods: 复制 %s 失败: %w", src, copyErr)
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		cleanup()
		return ModInfo{}, fmt.Errorf("mods: 设置文件权限失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return ModInfo{}, fmt.Errorf("mods: 关闭临时文件失败: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		cleanup()
		return ModInfo{}, fmt.Errorf("mods: 落盘 %s 失败: %w", target, err)
	}
	return ParseJar(ctx, target)
}

// Delete 删除 modsDir 下的一个 mod 文件。
func Delete(ctx context.Context, modsDir, fileName string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("mods: 删除已取消: %w", err)
	}
	path, err := Path(modsDir, fileName)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("mods: 文件 %q 不存在: %w", fileName, os.ErrNotExist)
		}
		return fmt.Errorf("mods: 检查 %s 失败: %w", path, err)
	}
	if info.IsDir() {
		return fmt.Errorf("mods: %q 不是 mod 文件: %w", fileName, ErrNotAMod)
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("mods: 删除 %s 失败: %w", path, err)
	}
	return nil
}

// Trash 校验 mod 文件并通过 move 把它移到回收站。
func Trash(ctx context.Context, modsDir, fileName string, move func(context.Context, string) error) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("mods: 移入回收站已取消: %w", err)
	}
	if move == nil {
		return fmt.Errorf("mods: 缺少回收站实现")
	}
	path, err := Path(modsDir, fileName)
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("mods: mod %q 不存在: %w", fileName, ErrNotAMod)
		}
		return fmt.Errorf("mods: 检查 %s 失败: %w", path, err)
	}
	if err := move(ctx, path); err != nil {
		return fmt.Errorf("mods: 移入回收站失败: %w", err)
	}
	return nil
}
