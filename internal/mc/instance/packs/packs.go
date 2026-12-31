// Package packs 管理实例游戏目录下的资源包（resourcepacks）与光影包（shaderpacks）。
package packs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrExists 表示资源目录下已有同名条目。
var ErrExists = errors.New("packs: 资源已存在")

// 资源目录类型。
const (
	// KindResourcePacks 是资源包目录。
	KindResourcePacks = "resourcepacks"
	// KindShaderPacks 是光影包目录。
	KindShaderPacks = "shaderpacks"
	// KindSchematics 是投影（schematic）目录。
	KindSchematics = "schematics"
)

// Dir 返回指定实例游戏目录下的资源目录。
func Dir(gameDir, kind string) (string, error) {
	switch kind {
	case KindResourcePacks, KindShaderPacks, KindSchematics:
		return filepath.Join(gameDir, kind), nil
	}
	return "", fmt.Errorf("packs: 未知的资源目录类型 %q", kind)
}

// Pack 是资源目录中的一项。
type Pack struct {
	// Name 是文件名或目录名。
	Name string
	// IsDir 表示目录形态的资源。
	IsDir bool
	// SizeBytes 是文件大小（目录为 0）。
	SizeBytes int64
}

// List 扫描资源目录；目录不存在时返回空。
func List(ctx context.Context, gameDir, kind string) ([]Pack, error) {
	dir, err := Dir(gameDir, kind)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("packs: 读取 %s 失败: %w", dir, err)
	}
	out := make([]Pack, 0, len(entries))
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("packs: 读取已取消: %w", err)
		}
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		item := Pack{Name: e.Name(), IsDir: e.IsDir()}
		if info, err := e.Info(); err == nil {
			item.SizeBytes = info.Size()
		}
		out = append(out, item)
	}
	return out, nil
}

// Import 把 zip 文件或目录形态的资源复制进资源目录。
func Import(ctx context.Context, gameDir, kind, path string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("packs: 导入已取消: %w", err)
	}
	dir, err := Dir(gameDir, kind)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("packs: 读取 %s 失败: %w", path, err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("packs: 创建目录失败: %w", err)
	}
	target := filepath.Join(dir, filepath.Base(path))
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("packs: %q 已存在: %w", filepath.Base(path), ErrExists)
	}
	if info.IsDir() {
		if err := copyTree(ctx, path, target); err != nil {
			_ = os.RemoveAll(target)
			return fmt.Errorf("packs: 复制失败: %w", err)
		}
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("packs: 读取失败: %w", err)
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return fmt.Errorf("packs: 写入失败: %w", err)
	}
	return nil
}

// Delete 删除资源目录下的指定条目。
func Delete(gameDir, kind, name string) error {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("packs: 名称非法: %q", name)
	}
	dir, err := Dir(gameDir, kind)
	if err != nil {
		return err
	}
	target := filepath.Join(dir, name)
	if _, err := os.Stat(target); err != nil {
		return fmt.Errorf("packs: 未找到 %q: %w", name, err)
	}
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("packs: 删除 %q 失败: %w", name, err)
	}
	return nil
}

// copyTree 递归复制目录。
func copyTree(ctx context.Context, src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}
