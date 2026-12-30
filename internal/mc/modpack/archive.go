package modpack

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// maxNestedArchiveSize 是嵌套整合包解压后的大小上限（2 GiB）。
const maxNestedArchiveSize = 2 << 30

// Unwrap 展开嵌套整合包，返回可供 Inspect 使用的归档路径与临时目录清理函数。
//
// 最多展开 maxDepth 层（如 modpack.zip / modpack.mrpack 条目）；
// 超过上限返回 ErrInvalidPack。无嵌套时直接返回原路径与空清理函数。
func Unwrap(ctx context.Context, archive string, maxDepth int) (string, func(), error) {
	if strings.TrimSpace(archive) == "" {
		return "", nil, fmt.Errorf("%w: 缺少整合包路径", ErrInvalidPack)
	}
	if maxDepth < 0 {
		maxDepth = 0
	}
	var temps []string
	cleanup := func() {
		for i := len(temps) - 1; i >= 0; i-- {
			_ = os.RemoveAll(temps[i])
		}
	}
	fail := func(err error) (string, func(), error) {
		cleanup()
		return "", nil, err
	}

	current := archive
	for depth := 0; depth < maxDepth; depth++ {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		nested, err := findNestedArchive(current)
		if err != nil {
			return fail(err)
		}
		if nested == "" {
			return current, cleanup, nil
		}
		temp, err := os.MkdirTemp("", "kusa-modpack-nested-*")
		if err != nil {
			return fail(fmt.Errorf("modpack: 创建嵌套解包临时目录失败: %w", err))
		}
		temps = append(temps, temp)
		out := filepath.Join(temp, filepath.Base(nested))
		if err := extractNested(current, nested, out); err != nil {
			return fail(err)
		}
		current = out
	}

	nested, err := findNestedArchive(current)
	if err != nil {
		return fail(err)
	}
	if nested != "" {
		return fail(fmt.Errorf("%w: 嵌套整合包层数超过上限 %d", ErrInvalidPack, maxDepth))
	}
	return current, cleanup, nil
}

// findNestedArchive 在压缩包内查找约定的嵌套整合包条目。
func findNestedArchive(archive string) (string, error) {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return "", fmt.Errorf("%w: 打开压缩包失败: %v", ErrInvalidPack, err)
	}
	defer zr.Close()

	var depth2 string
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := normalizeEntry(f.Name)
		base := name
		if i := strings.LastIndexByte(name, '/'); i >= 0 {
			base = name[i+1:]
		}
		if base != "modpack.zip" && base != "modpack.mrpack" {
			continue
		}
		depth := strings.Count(name, "/")
		switch {
		case name == "modpack.zip":
			return name, nil
		case name == "modpack.mrpack":
			if depth2 == "" {
				depth2 = name
			}
		case depth == 1:
			if depth2 == "" {
				depth2 = name
			}
		}
	}
	return depth2, nil
}

// extractNested 安全解出嵌套整合包条目并限制大小。
func extractNested(archive, entryName, dest string) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return fmt.Errorf("%w: 打开压缩包失败: %v", ErrInvalidPack, err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if normalizeEntry(f.Name) != entryName {
			continue
		}
		if f.UncompressedSize64 > maxNestedArchiveSize {
			return fmt.Errorf("%w: 嵌套整合包超过大小上限", ErrInvalidPack)
		}
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("%w: 读取嵌套整合包失败: %v", ErrInvalidPack, err)
		}
		defer rc.Close()
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return fmt.Errorf("modpack: 写入嵌套整合包失败: %w", err)
		}
		written, copyErr := io.Copy(out, io.LimitReader(rc, maxNestedArchiveSize+1))
		closeErr := out.Close()
		if copyErr != nil {
			os.Remove(dest)
			return fmt.Errorf("modpack: 解出嵌套整合包失败: %w", copyErr)
		}
		if written > maxNestedArchiveSize {
			os.Remove(dest)
			return fmt.Errorf("%w: 嵌套整合包超过大小上限", ErrInvalidPack)
		}
		if closeErr != nil {
			os.Remove(dest)
			return fmt.Errorf("modpack: 写入嵌套整合包失败: %w", closeErr)
		}
		return nil
	}
	return fmt.Errorf("%w: 压缩包内缺少嵌套条目 %q", ErrInvalidPack, entryName)
}

// extractOverride 把 zip 条目原子写入目标文件。
func extractOverride(src *zip.File, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	rc, err := src.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".kusa-override-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := io.Copy(tmp, rc); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, dest); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}
