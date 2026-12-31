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

// Copy 把实例版本目录完整复制为 to，并同步版本 JSON/JAR 文件名与 id。
//
// 只复制实例自身目录（versions/<from>），不触碰共享 GameRoot 或共享 mods/saves。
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
		return Instance{}, fmt.Errorf("%w: 目标实例名与来源相同 %q", ErrDuplicate, to)
	}
	srcDir, err := m.Dir(from)
	if err != nil {
		return Instance{}, err
	}
	if err := os.MkdirAll(m.VersionsRoot(), 0o755); err != nil {
		return Instance{}, fmt.Errorf("instance: 创建 versions 目录失败: %w", err)
	}
	dstDir := filepath.Join(m.VersionsRoot(), to)
	if _, statErr := os.Stat(dstDir); statErr == nil {
		return Instance{}, fmt.Errorf("%w: %q", ErrDuplicate, to)
	} else if !os.IsNotExist(statErr) {
		return Instance{}, statErr
	}
	inst, err := m.Get(ctx, from)
	if err != nil {
		return Instance{}, err
	}
	staging, err := os.MkdirTemp(m.VersionsRoot(), ".copy-*")
	if err != nil {
		return Instance{}, fmt.Errorf("instance: 创建复制临时目录失败: %w", err)
	}
	defer os.RemoveAll(staging)
	if err := copyTree(ctx, srcDir, staging); err != nil {
		return Instance{}, fmt.Errorf("instance: 复制实例 %q 失败: %w", from, err)
	}
	if err := renameVersionIdentity(staging, from, to); err != nil {
		return Instance{}, err
	}
	now := time.Now()
	inst.Name = to
	inst.VersionID = to
	inst.CreatedAt = now
	inst.UpdatedAt = now
	if err := m.writeMeta(staging, inst); err != nil {
		return Instance{}, err
	}
	if err := os.Rename(staging, dstDir); err != nil {
		return Instance{}, fmt.Errorf("instance: 落盘复制实例 %q 失败: %w", to, err)
	}
	return inst, nil
}

// ImportArchive 从实例导出 zip 导入为新实例，落盘到 versions/<实例名>。
func (m *Manager) ImportArchive(ctx context.Context, archivePath string) (Instance, error) {
	if err := ctx.Err(); err != nil {
		return Instance{}, fmt.Errorf("instance: 导入实例已取消: %w", err)
	}
	if strings.TrimSpace(archivePath) == "" {
		return Instance{}, fmt.Errorf("instance: 实例压缩包路径不能为空")
	}
	if err := os.MkdirAll(m.VersionsRoot(), 0o755); err != nil {
		return Instance{}, fmt.Errorf("instance: 创建 versions 目录失败: %w", err)
	}
	staging, err := os.MkdirTemp(m.VersionsRoot(), ".import-*")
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
				return Instance{}, err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return Instance{}, err
		}
		if err := extractArchiveFile(dst, entry); err != nil {
			return Instance{}, err
		}
	}

	base, err := locateImportedInstance(staging)
	if err != nil {
		return Instance{}, err
	}
	inst := Instance{Isolated: true}
	if data, readErr := os.ReadFile(filepath.Join(base, MetaFileName)); readErr == nil {
		if err := json.Unmarshal(data, &inst); err != nil {
			return Instance{}, fmt.Errorf("instance: %w: 解析实例元数据失败: %w", ErrCorruptMetadata, err)
		}
	} else if !os.IsNotExist(readErr) {
		return Instance{}, readErr
	}
	inst.Name = strings.TrimSpace(inst.Name)
	if inst.Name == "" {
		inst.Name = strings.TrimSuffix(filepath.Base(archivePath), filepath.Ext(archivePath))
	}
	if err := inst.Validate(); err != nil {
		return Instance{}, err
	}
	target := filepath.Join(m.VersionsRoot(), inst.Name)
	if _, statErr := os.Stat(target); statErr == nil {
		return Instance{}, fmt.Errorf("%w: %q", ErrDuplicate, inst.Name)
	} else if !os.IsNotExist(statErr) {
		return Instance{}, statErr
	}
	if findVersionJSON(base, inst.Name) == "" {
		if strings.TrimSpace(inst.VersionID) == "" || inst.VersionID == inst.Name {
			return Instance{}, fmt.Errorf("instance: %w: 压缩包缺少版本清单", ErrCorruptMetadata)
		}
		obj := map[string]json.RawMessage{}
		setJSONString(obj, "id", inst.Name)
		setJSONString(obj, "inheritsFrom", inst.VersionID)
		out, err := json.MarshalIndent(obj, "", "  ")
		if err != nil {
			return Instance{}, err
		}
		if err := os.WriteFile(filepath.Join(base, inst.Name+".json"), out, 0o644); err != nil {
			return Instance{}, err
		}
	}
	if err := renameVersionIdentity(base, "", inst.Name); err != nil {
		return Instance{}, err
	}
	now := time.Now()
	inst.VersionID = inst.Name
	inst.CreatedAt = now
	inst.UpdatedAt = now
	if err := m.writeMeta(base, inst); err != nil {
		return Instance{}, err
	}
	if err := os.Rename(base, target); err != nil {
		return Instance{}, fmt.Errorf("instance: 落盘导入实例 %q 失败: %w", inst.Name, err)
	}
	return inst, nil
}

// locateImportedInstance 在解压目录中定位含 instance.json 或版本 json 的实例根。
func locateImportedInstance(staging string) (string, error) {
	isInstanceDir := func(dir string) bool {
		if _, err := os.Stat(filepath.Join(dir, MetaFileName)); err == nil {
			return true
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return false
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") && e.Name() != MetaFileName {
				return true
			}
		}
		return false
	}
	if isInstanceDir(staging) {
		return staging, nil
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
		if !isInstanceDir(dir) {
			continue
		}
		if found != "" {
			return "", fmt.Errorf("instance: %w: 压缩包含多个实例目录", ErrCorruptMetadata)
		}
		found = dir
	}
	if found == "" {
		return "", fmt.Errorf("instance: %w: 压缩包缺少实例配置或版本清单", ErrCorruptMetadata)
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
