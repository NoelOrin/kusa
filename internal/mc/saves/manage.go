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

// validateID 校验存档目录名，拒绝路径分隔符与上级目录引用。
func validateID(savesDir, id string) (string, error) {
	if id == "" || id == "." || id == ".." || filepath.Base(id) != id || strings.ContainsAny(id, `/\`) {
		return "", fmt.Errorf("saves: 存档标识非法: %q", id)
	}
	dir := filepath.Join(savesDir, id)
	if filepath.Dir(filepath.Clean(dir)) != filepath.Clean(savesDir) {
		return "", fmt.Errorf("saves: 存档路径越界: %q", id)
	}
	return dir, nil
}

// Delete 删除 savesDir 下的指定存档目录。
func Delete(ctx context.Context, savesDir, id string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("saves: 删除已取消: %w", err)
	}
	dir, err := validateID(savesDir, id)
	if err != nil {
		return err
	}
	info, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("saves: 存档 %q 不存在: %w", id, ErrNotFound)
		}
		return fmt.Errorf("saves: 检查 %s 失败: %w", dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("saves: %q 不是存档目录: %w", id, ErrNotFound)
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("saves: 删除存档 %q 失败: %w", id, err)
	}
	return nil
}

// Trash 校验存档目录并通过 move 把它移到回收站。
//
// move 由调用方注入（通常为平台回收站能力）；不支持回收站的平台会返回错误，
// 由上层决定是否转为永久删除确认。
func Trash(ctx context.Context, savesDir, id string, move func(context.Context, string) error) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("saves: 移入回收站已取消: %w", err)
	}
	if move == nil {
		return fmt.Errorf("saves: 缺少回收站实现")
	}
	dir, err := validateID(savesDir, id)
	if err != nil {
		return err
	}
	info, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("saves: 存档 %q 不存在: %w", id, ErrNotFound)
		}
		return fmt.Errorf("saves: 检查 %s 失败: %w", dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("saves: %q 不是存档目录: %w", id, ErrNotFound)
	}
	if err := move(ctx, dir); err != nil {
		return fmt.Errorf("saves: 移入回收站失败: %w", err)
	}
	return nil
}

// Export 把指定存档打包为 zip（zip 内以存档目录名为根，可被 Import 还原）。
//
// 先写 dest.part 再 rename；目标位于存档目录内部时拒绝，避免把备份写进自身。
func Export(ctx context.Context, savesDir, id, dest string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("saves: 导出已取消: %w", err)
	}
	if strings.TrimSpace(dest) == "" {
		return fmt.Errorf("saves: 导出路径不能为空")
	}
	dir, err := validateID(savesDir, id)
	if err != nil {
		return err
	}
	info, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("saves: 存档 %q 不存在: %w", id, ErrNotFound)
		}
		return fmt.Errorf("saves: 检查 %s 失败: %w", dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("saves: %q 不是存档目录: %w", id, ErrNotFound)
	}
	if _, err := os.Stat(filepath.Join(dir, "level.dat")); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("saves: %s 缺少 level.dat: %w", dir, ErrLevelDatMissing)
		}
		return fmt.Errorf("saves: 检查 level.dat 失败: %w", err)
	}
	destClean, err := filepath.Abs(dest)
	if err != nil {
		return fmt.Errorf("saves: 解析导出路径失败: %w", err)
	}
	dirClean, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("saves: 解析存档路径失败: %w", err)
	}
	if destClean == dirClean || strings.HasPrefix(destClean, dirClean+string(os.PathSeparator)) {
		return fmt.Errorf("saves: 导出路径不能位于存档目录内: %s", dest)
	}

	part := dest + ".part"
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("saves: 创建导出目录失败: %w", err)
	}
	f, err := os.Create(part)
	if err != nil {
		return fmt.Errorf("saves: 创建导出临时文件失败: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(part)
		}
	}()
	zw := zip.NewWriter(f)
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("拒绝符号链接 %s", path)
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		hdr := &zip.FileHeader{Name: id + "/" + filepath.ToSlash(rel), Method: zip.Deflate}
		if fi, statErr := d.Info(); statErr == nil {
			hdr.Modified = fi.ModTime()
		}
		hdr.SetMode(0o644)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(w, src)
		closeErr := src.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
	if err != nil {
		zw.Close()
		f.Close()
		return fmt.Errorf("saves: 导出存档 %q 失败: %w", id, err)
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return fmt.Errorf("saves: 关闭导出 zip 失败: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("saves: 关闭导出文件失败: %w", err)
	}
	if err := os.Rename(part, dest); err != nil {
		return fmt.Errorf("saves: 提交导出文件失败: %w", err)
	}
	committed = true
	return nil
}
