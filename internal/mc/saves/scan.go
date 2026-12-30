package saves

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/NoelOrin/kusa/internal/nbt"
)

// Scan 扫描 savesDir 下的所有有效存档。
//
// 目录不存在时返回空切片与 nil；损坏存档以 ScanError 汇集并经 errors.Join 返回，
// 不阻断其他存档。无 level.dat 的目录视为非存档跳过。
func Scan(ctx context.Context, savesDir string) ([]Save, error) {
	entries, err := os.ReadDir(savesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("saves: 读取 %s 失败: %w", savesDir, err)
	}
	out := make([]Save, 0, len(entries))
	var problems []error
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("saves: 扫描取消: %w", err)
		}
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := filepath.Join(savesDir, e.Name())
		if _, err := os.Stat(filepath.Join(dir, "level.dat")); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			problems = append(problems, &ScanError{Path: dir, Err: err})
			continue
		}
		save, err := Load(ctx, dir)
		if err != nil {
			problems = append(problems, &ScanError{Path: dir, Err: err})
			continue
		}
		out = append(out, save)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out, errors.Join(problems...)
}

// Load 读取单个存档目录的元数据与体积。
func Load(ctx context.Context, dir string) (Save, error) {
	if err := ctx.Err(); err != nil {
		return Save{}, fmt.Errorf("saves: 读取取消: %w", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return Save{}, fmt.Errorf("saves: 存档 %s 不存在: %w", dir, ErrNotFound)
		}
		return Save{}, fmt.Errorf("saves: 检查 %s 失败: %w", dir, err)
	}
	levelPath := filepath.Join(dir, "level.dat")
	if _, err := os.Stat(levelPath); err != nil {
		if os.IsNotExist(err) {
			return Save{}, fmt.Errorf("saves: %s 缺少 level.dat: %w", dir, ErrLevelDatMissing)
		}
		return Save{}, fmt.Errorf("saves: 检查 %s 失败: %w", levelPath, err)
	}
	root, err := nbt.ReadGzip(levelPath)
	if err != nil {
		return Save{}, fmt.Errorf("saves: 解析 %s 失败: %w", levelPath, errors.Join(ErrCorruptNBT, err))
	}
	level, err := ParseLevel(root)
	if err != nil {
		return Save{}, fmt.Errorf("saves: 解析 %s 失败: %w", levelPath, err)
	}
	var size int64
	err = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !d.IsDir() {
			fi, err := d.Info()
			if err != nil {
				return err
			}
			size += fi.Size()
		}
		return nil
	})
	if err != nil {
		return Save{}, fmt.Errorf("saves: 统计 %s 大小失败: %w", dir, err)
	}
	return Save{
		ID:        filepath.Base(dir),
		Dir:       dir,
		LevelData: level,
		SizeBytes: size,
		ModTime:   info.ModTime(),
	}, nil
}
