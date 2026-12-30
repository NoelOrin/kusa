package instance

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Copy 把实例目录完整复制为 to，并重写 instance.json 的名称与时间戳。
//
// 只复制实例自身目录，不触碰共享的 GameRoot 或共享 mods/saves 目录。
func (m *Manager) Copy(ctx context.Context, from, to string) (Instance, error) {
	if err := ctx.Err(); err != nil {
		return Instance{}, fmt.Errorf("instance: 复制实例已取消: %w", err)
	}
	if err := validateName(from); err != nil {
		return Instance{}, err
	}
	if err := validateName(to); err != nil {
		return Instance{}, err
	}
	if from == to {
		return Instance{}, fmt.Errorf("instance: %w: 目标实例名与来源相同 %q", ErrDuplicate, to)
	}
	srcDir := filepath.Join(m.InstancesRoot, from)
	dstDir := filepath.Join(m.InstancesRoot, to)
	if info, err := os.Stat(srcDir); err != nil {
		if os.IsNotExist(err) {
			return Instance{}, fmt.Errorf("instance: %w: %q", ErrNotFound, from)
		}
		return Instance{}, fmt.Errorf("instance: 检查 %s 失败: %w", srcDir, err)
	} else if !info.IsDir() {
		return Instance{}, fmt.Errorf("instance: %w: %q 不是目录", ErrNotFound, from)
	}
	if _, err := os.Stat(dstDir); err == nil {
		return Instance{}, fmt.Errorf("instance: %w: %q", ErrDuplicate, to)
	} else if !os.IsNotExist(err) {
		return Instance{}, fmt.Errorf("instance: 检查 %s 失败: %w", dstDir, err)
	}
	inst, err := m.Get(ctx, from)
	if err != nil {
		return Instance{}, err
	}
	staging, err := os.MkdirTemp(m.InstancesRoot, ".copy-*")
	if err != nil {
		return Instance{}, fmt.Errorf("instance: 创建复制临时目录失败: %w", err)
	}
	defer os.RemoveAll(staging)
	if err := copyTree(ctx, srcDir, staging); err != nil {
		return Instance{}, fmt.Errorf("instance: 复制实例 %q 失败: %w", from, err)
	}
	now := time.Now()
	inst.Name = to
	inst.CreatedAt = now
	inst.UpdatedAt = now
	if err := m.writeMeta(staging, inst); err != nil {
		return Instance{}, err
	}
	if err := os.Rename(staging, dstDir); err != nil {
		return Instance{}, fmt.Errorf("instance: 落盘复制实例 %q 失败: %w", to, err)
	}
	if err := EnsureLayout(LayoutFor(dstDir, inst)); err != nil {
		os.RemoveAll(dstDir)
		return Instance{}, err
	}
	return inst, nil
}

// ImportArchive 从实例导出 zip 导入为新实例。
//
// 压缩包可以以 instance.json 为根，也可以包在单层目录里；条目路径越界或含符号链接时拒绝。
// 实例名取自 instance.json，未填时取压缩包文件名；同名实例已存在返回 ErrDuplicate。
func (m *Manager) ImportArchive(ctx context.Context, archivePath string) (Instance, error) {
	if err := ctx.Err(); err != nil {
		return Instance{}, fmt.Errorf("instance: 导入实例已取消: %w", err)
	}
	if strings.TrimSpace(archivePath) == "" {
		return Instance{}, fmt.Errorf("instance: 实例压缩包路径不能为空")
	}
	if err := os.MkdirAll(m.InstancesRoot, 0o755); err != nil {
		return Instance{}, fmt.Errorf("instance: 创建实例根目录失败: %w", err)
	}
	staging, err := os.MkdirTemp(m.InstancesRoot, ".import-*")
	if err != nil {
		return Instance{}, fmt.Errorf("instance: 创建导入临时目录失败: %w", err)
	}
	defer os.RemoveAll(staging)

	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return Instance{}, fmt.Errorf("instance: 打开实例压缩包 %s 失败: %w", archivePath, err)
	}
	defer zr.Close()
	for _, entry := range zr.File {
		if err := ctx.Err(); err != nil {
			return Instance{}, fmt.Errorf("instance: 导入实例已取消: %w", err)
		}
		clean := filepath.Clean(filepath.FromSlash(entry.Name))
		if clean == "." {
			continue
		}
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
			return Instance{}, fmt.Errorf("instance: 实例压缩包条目路径非法 %q", entry.Name)
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			return Instance{}, fmt.Errorf("instance: 实例压缩包不允许符号链接 %q", entry.Name)
		}
		dst := filepath.Join(staging, clean)
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return Instance{}, fmt.Errorf("instance: 创建实例目录失败: %w", err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return Instance{}, fmt.Errorf("instance: 创建实例父目录失败: %w", err)
		}
		if err := extractArchiveFile(dst, entry); err != nil {
			return Instance{}, err
		}
	}

	base, err := locateImportedInstance(staging)
	if err != nil {
		return Instance{}, err
	}
	data, err := os.ReadFile(filepath.Join(base, MetaFileName))
	if err != nil {
		return Instance{}, fmt.Errorf("instance: %w: 读取实例元数据失败: %v", ErrCorruptMetadata, err)
	}
	var inst Instance
	if err := json.Unmarshal(data, &inst); err != nil {
		return Instance{}, fmt.Errorf("instance: %w: 解析实例元数据失败: %w", ErrCorruptMetadata, err)
	}
	inst.Name = strings.TrimSpace(inst.Name)
	if inst.Name == "" {
		inst.Name = strings.TrimSuffix(filepath.Base(archivePath), filepath.Ext(archivePath))
	}
	if err := inst.Validate(); err != nil {
		return Instance{}, err
	}
	target := filepath.Join(m.InstancesRoot, inst.Name)
	if _, err := os.Stat(target); err == nil {
		return Instance{}, fmt.Errorf("instance: %w: %q", ErrDuplicate, inst.Name)
	} else if !os.IsNotExist(err) {
		return Instance{}, fmt.Errorf("instance: 检查 %s 失败: %w", target, err)
	}
	now := time.Now()
	inst.CreatedAt = now
	inst.UpdatedAt = now
	if err := m.writeMeta(base, inst); err != nil {
		return Instance{}, err
	}
	if err := os.Rename(base, target); err != nil {
		return Instance{}, fmt.Errorf("instance: 落盘导入实例 %q 失败: %w", inst.Name, err)
	}
	if err := EnsureLayout(LayoutFor(target, inst)); err != nil {
		os.RemoveAll(target)
		return Instance{}, err
	}
	return inst, nil
}

// locateImportedInstance 在解压目录中定位含 instance.json 的实例根。
func locateImportedInstance(staging string) (string, error) {
	if _, err := os.Stat(filepath.Join(staging, MetaFileName)); err == nil {
		return staging, nil
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("instance: 检查实例元数据失败: %w", err)
	}
	entries, err := os.ReadDir(staging)
	if err != nil {
		return "", fmt.Errorf("instance: 读取解压目录失败: %w", err)
	}
	var found string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := filepath.Join(staging, e.Name())
		if _, err := os.Stat(filepath.Join(dir, MetaFileName)); err != nil {
			continue
		}
		if found != "" {
			return "", fmt.Errorf("instance: %w: 压缩包含多个实例目录", ErrCorruptMetadata)
		}
		found = dir
	}
	if found == "" {
		return "", fmt.Errorf("instance: %w: 压缩包缺少 %s", ErrCorruptMetadata, MetaFileName)
	}
	return found, nil
}

// extractArchiveFile 把 zip 条目写入 dst。
func extractArchiveFile(dst string, entry *zip.File) error {
	src, err := entry.Open()
	if err != nil {
		return fmt.Errorf("instance: 打开压缩包条目 %s 失败: %w", entry.Name, err)
	}
	defer src.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("instance: 创建 %s 失败: %w", dst, err)
	}
	if _, err := io.Copy(out, src); err != nil {
		out.Close()
		return fmt.Errorf("instance: 解压 %s 失败: %w", entry.Name, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("instance: 关闭 %s 失败: %w", dst, err)
	}
	return nil
}

// copyTree 递归复制目录树；遇到符号链接直接报错，避免把外部文件带进实例。
func copyTree(ctx context.Context, src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("拒绝符号链接 %s", path)
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		return copyTreeFile(target, path)
	})
}

// copyTreeFile 复制单个普通文件并保留权限位。
func copyTreeFile(dst, src string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
