package saves

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Import 从目录或 zip 导入存档到 savesDir，返回导入后的存档快照。
func Import(ctx context.Context, src, savesDir string) (Save, error) {
	info, err := os.Stat(src)
	if err != nil {
		return Save{}, fmt.Errorf("saves: 检查来源 %s 失败: %w", src, err)
	}
	if info.IsDir() {
		return importDir(ctx, src, savesDir)
	}
	if !strings.EqualFold(filepath.Ext(src), ".zip") {
		return Save{}, fmt.Errorf("saves: 不支持的存档来源 %s", src)
	}
	return importZip(ctx, src, savesDir)
}

func importDir(ctx context.Context, src, savesDir string) (Save, error) {
	if _, err := os.Stat(filepath.Join(src, "level.dat")); err != nil {
		if os.IsNotExist(err) {
			return Save{}, fmt.Errorf("saves: %s 缺少 level.dat: %w", src, ErrLevelDatMissing)
		}
		return Save{}, fmt.Errorf("saves: 检查 level.dat 失败: %w", err)
	}
	if err := os.MkdirAll(savesDir, 0o755); err != nil {
		return Save{}, fmt.Errorf("saves: 创建 %s 失败: %w", savesDir, err)
	}
	name := filepath.Base(src)
	target := filepath.Join(savesDir, name)
	if _, err := os.Stat(target); err == nil {
		return Save{}, fmt.Errorf("saves: 目标已存在 %s: %w", target, os.ErrExist)
	} else if !os.IsNotExist(err) {
		return Save{}, fmt.Errorf("saves: 检查 %s 失败: %w", target, err)
	}
	staging, err := os.MkdirTemp(savesDir, ".import-*")
	if err != nil {
		return Save{}, fmt.Errorf("saves: 创建临时目录失败: %w", err)
	}
	defer os.RemoveAll(staging)
	stageTarget := filepath.Join(staging, name)
	err = filepath.WalkDir(src, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("saves: 拒绝符号链接 %s", path)
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		dst := filepath.Join(stageTarget, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		return copyFile(dst, path)
	})
	if err != nil {
		return Save{}, fmt.Errorf("saves: 复制 %s 失败: %w", src, err)
	}
	if err := os.Rename(stageTarget, target); err != nil {
		return Save{}, fmt.Errorf("saves: 落盘 %s 失败: %w", target, err)
	}
	return Load(ctx, target)
}

func importZip(ctx context.Context, src, savesDir string) (Save, error) {
	if err := os.MkdirAll(savesDir, 0o755); err != nil {
		return Save{}, fmt.Errorf("saves: 创建 %s 失败: %w", savesDir, err)
	}
	staging, err := os.MkdirTemp(savesDir, ".import-*")
	if err != nil {
		return Save{}, fmt.Errorf("saves: 创建临时目录失败: %w", err)
	}
	defer os.RemoveAll(staging)
	zr, err := zip.OpenReader(src)
	if err != nil {
		return Save{}, fmt.Errorf("saves: 打开 %s 失败: %w", src, err)
	}
	defer zr.Close()
	for _, entry := range zr.File {
		if err := ctx.Err(); err != nil {
			return Save{}, fmt.Errorf("saves: 导入取消: %w", err)
		}
		clean := filepath.Clean(entry.Name)
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
			return Save{}, fmt.Errorf("saves: zip 条目路径非法 %q", entry.Name)
		}
		dst := filepath.Join(staging, clean)
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return Save{}, fmt.Errorf("saves: 创建 zip 目录失败: %w", err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return Save{}, fmt.Errorf("saves: 创建 zip 父目录失败: %w", err)
		}
		if err := extractZipFile(dst, entry); err != nil {
			return Save{}, err
		}
	}
	stageDir, name, err := locateImportedSave(staging, src)
	if err != nil {
		return Save{}, err
	}
	target := filepath.Join(savesDir, name)
	if _, err := os.Stat(target); err == nil {
		return Save{}, fmt.Errorf("saves: 目标已存在 %s: %w", target, os.ErrExist)
	} else if !os.IsNotExist(err) {
		return Save{}, fmt.Errorf("saves: 检查 %s 失败: %w", target, err)
	}
	if err := os.Rename(stageDir, target); err != nil {
		return Save{}, fmt.Errorf("saves: 落盘 %s 失败: %w", target, err)
	}
	return Load(ctx, target)
}

func locateImportedSave(staging, src string) (string, string, error) {
	if _, err := os.Stat(filepath.Join(staging, "level.dat")); err == nil {
		return staging, strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)), nil
	} else if !os.IsNotExist(err) {
		return "", "", fmt.Errorf("saves: 检查 level.dat 失败: %w", err)
	}
	entries, err := os.ReadDir(staging)
	if err != nil {
		return "", "", fmt.Errorf("saves: 读取解压目录失败: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(staging, e.Name())
		if _, err := os.Stat(filepath.Join(dir, "level.dat")); err == nil {
			return dir, e.Name(), nil
		}
	}
	return "", "", fmt.Errorf("saves: %s 缺少 level.dat: %w", src, ErrLevelDatMissing)
}

func extractZipFile(dst string, entry *zip.File) error {
	src, err := entry.Open()
	if err != nil {
		return fmt.Errorf("saves: 打开 zip 条目 %s 失败: %w", entry.Name, err)
	}
	defer src.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("saves: 创建 %s 失败: %w", dst, err)
	}
	defer out.Close()
	if _, err := io.Copy(out, src); err != nil {
		return fmt.Errorf("saves: 解压 %s 失败: %w", entry.Name, err)
	}
	return nil
}

func copyFile(dst, src string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
