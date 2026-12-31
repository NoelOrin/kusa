package saves

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/NoelOrin/kusa/internal/nbt"
)

// Rename 把存档 id 重命名为 newID：目录改名并同步 level.dat 的 LevelName。
func Rename(ctx context.Context, savesDir, id, newID string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("saves: 重命名已取消: %w", err)
	}
	dir, err := validateID(savesDir, id)
	if err != nil {
		return err
	}
	newDir, err := validateID(savesDir, newID)
	if err != nil {
		return err
	}
	if err := checkSaveDir(dir, id); err != nil {
		return err
	}
	if _, err := os.Stat(newDir); err == nil {
		return fmt.Errorf("saves: 存档 %q 已存在: %w", newID, ErrExists)
	}
	root, levelErr := nbt.ReadGzip(filepath.Join(dir, "level.dat"))
	if err := os.Rename(dir, newDir); err != nil {
		return fmt.Errorf("saves: 重命名存档 %q 失败: %w", id, err)
	}
	if levelErr == nil {
		writeLevelName(filepath.Join(newDir, "level.dat"), root, newID)
	}
	return nil
}

// Copy 把存档 id 完整复制为 newID（含 level.dat 的 LevelName 同步）。
func Copy(ctx context.Context, savesDir, id, newID string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("saves: 复制已取消: %w", err)
	}
	dir, err := validateID(savesDir, id)
	if err != nil {
		return err
	}
	newDir, err := validateID(savesDir, newID)
	if err != nil {
		return err
	}
	if err := checkSaveDir(dir, id); err != nil {
		return err
	}
	if _, err := os.Stat(newDir); err == nil {
		return fmt.Errorf("saves: 存档 %q 已存在: %w", newID, ErrExists)
	}
	if err := copyTree(ctx, dir, newDir); err != nil {
		_ = os.RemoveAll(newDir)
		return fmt.Errorf("saves: 复制存档 %q 失败: %w", id, err)
	}
	if root, err := nbt.ReadGzip(filepath.Join(newDir, "level.dat")); err == nil {
		writeLevelName(filepath.Join(newDir, "level.dat"), root, newID)
	}
	return nil
}

// checkSaveDir 确认存档目录存在且带 level.dat。
func checkSaveDir(dir, id string) error {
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
	return nil
}

// writeLevelName 把 level.dat 的 Data.LevelName 写成 name；解析失败时保持原文件不动。
func writeLevelName(levelPath string, root map[string]any, name string) {
	data, ok := root["Data"].(map[string]any)
	if !ok {
		return
	}
	data["LevelName"] = name
	root["Data"] = data
	_ = nbt.WriteGzip(levelPath, root)
}

// copyTree 递归复制目录（普通文件按内容复制，符号链接跳过）。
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

// Datapack 是存档 datapacks 目录中的一项。
type Datapack struct {
	// Name 是数据包文件名或目录名。
	Name string
	// IsDir 表示这是一个目录形态的数据包。
	IsDir bool
	// SizeBytes 是文件大小（目录为 0）。
	SizeBytes int64
}

// datapacksDir 返回存档数据包目录。
func datapacksDir(savesDir, id string) (string, error) {
	dir, err := validateID(savesDir, id)
	if err != nil {
		return "", err
	}
	if err := checkSaveDir(dir, id); err != nil {
		return "", err
	}
	return filepath.Join(dir, "datapacks"), nil
}

// ListDatapacks 扫描存档的 datapacks 目录（不存在返回空）。
func ListDatapacks(ctx context.Context, savesDir, id string) ([]Datapack, error) {
	dir, err := datapacksDir(savesDir, id)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("saves: 读取数据包目录失败: %w", err)
	}
	out := make([]Datapack, 0, len(entries))
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("saves: 读取数据包已取消: %w", err)
		}
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		item := Datapack{Name: e.Name(), IsDir: e.IsDir()}
		if info, err := e.Info(); err == nil {
			item.SizeBytes = info.Size()
		}
		out = append(out, item)
	}
	return out, nil
}

// ImportDatapack 把 zip 文件或目录形态的数据包复制进存档的 datapacks 目录。
func ImportDatapack(ctx context.Context, savesDir, id, path string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("saves: 导入数据包已取消: %w", err)
	}
	dir, err := datapacksDir(savesDir, id)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("saves: 读取数据包 %s 失败: %w", path, err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("saves: 创建数据包目录失败: %w", err)
	}
	target := filepath.Join(dir, filepath.Base(path))
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("saves: 数据包 %q 已存在: %w", filepath.Base(path), ErrExists)
	}
	if info.IsDir() {
		if err := copyTree(ctx, path, target); err != nil {
			_ = os.RemoveAll(target)
			return fmt.Errorf("saves: 复制数据包失败: %w", err)
		}
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("saves: 读取数据包失败: %w", err)
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return fmt.Errorf("saves: 写入数据包失败: %w", err)
	}
	return nil
}

// DeleteDatapack 删除存档 datapacks 目录下的指定项。
func DeleteDatapack(savesDir, id, name string) error {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("saves: 数据包名称非法: %q", name)
	}
	dir, err := datapacksDir(savesDir, id)
	if err != nil {
		return err
	}
	target := filepath.Join(dir, name)
	if _, err := os.Stat(target); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("saves: 数据包 %q 不存在: %w", name, ErrNotFound)
		}
		return err
	}
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("saves: 删除数据包 %q 失败: %w", name, err)
	}
	return nil
}
