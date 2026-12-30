package instance

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// ExportOptions 控制实例导出时打包哪些目录。
type ExportOptions struct {
	// IncludeSaves 是否包含 saves/。
	IncludeSaves bool
	// IncludeMods 是否包含 mods/。
	IncludeMods bool
	// IncludeConfigs 是否包含 config/。
	IncludeConfigs bool
}

// ExportProgress 是导出进度的只读快照。
type ExportProgress struct {
	// Done 是已处理的文件数。
	Done int
	// Total 是总文件数。
	Total int
	// Current 是当前文件的 zip 内相对路径。
	Current string
}

type exportEntry struct {
	abs string
	rel string
}

// Export 把实例打包成 zip：先写 <dest>.part，成功后 rename 到 dest。
//
// 根目录文件（含 instance.json）总是包含；saves/mods/config 按选项包含。
// onProgress 由本方法串行调用；取消或失败会清理 .part 文件。
func (m *Manager) Export(ctx context.Context, name, dest string, opts ExportOptions, onProgress func(ExportProgress)) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("instance: 导出已取消: %w", err)
	}
	if _, err := m.Get(ctx, name); err != nil {
		return err
	}
	instanceDir, err := m.Dir(name)
	if err != nil {
		return err
	}

	entries, err := collectExportEntries(instanceDir, opts)
	if err != nil {
		return err
	}
	total := len(entries)

	part := dest + ".part"
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("instance: 创建导出目录失败: %w", err)
	}
	f, err := os.Create(part)
	if err != nil {
		return fmt.Errorf("instance: 创建导出临时文件失败: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(part)
		}
	}()

	zw := zip.NewWriter(f)
	var progressMu sync.Mutex
	report := func(p ExportProgress) {
		if onProgress == nil {
			return
		}
		progressMu.Lock()
		onProgress(p)
		progressMu.Unlock()
	}

	for i, ent := range entries {
		if err := ctx.Err(); err != nil {
			zw.Close()
			f.Close()
			return fmt.Errorf("instance: 导出已取消: %w", err)
		}
		if err := addZipFile(zw, ent); err != nil {
			zw.Close()
			f.Close()
			return err
		}
		report(ExportProgress{Done: i + 1, Total: total, Current: ent.rel})
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return fmt.Errorf("instance: 关闭导出 zip 失败: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("instance: 关闭导出文件失败: %w", err)
	}
	if err := os.Rename(part, dest); err != nil {
		return fmt.Errorf("instance: 提交导出文件失败: %w", err)
	}
	committed = true
	return nil
}

func collectExportEntries(instanceDir string, opts ExportOptions) ([]exportEntry, error) {
	top, err := os.ReadDir(instanceDir)
	if err != nil {
		return nil, fmt.Errorf("instance: 读取实例目录失败: %w", err)
	}
	var out []exportEntry
	for _, e := range top {
		name := e.Name()
		full := filepath.Join(instanceDir, name)
		if e.IsDir() {
			include := false
			switch name {
			case "saves":
				include = opts.IncludeSaves
			case "mods":
				include = opts.IncludeMods
			case "config":
				include = opts.IncludeConfigs
			}
			if !include {
				continue
			}
			err := filepath.WalkDir(full, func(path string, d os.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if d.IsDir() {
					return nil
				}
				if !d.Type().IsRegular() {
					return nil
				}
				rel, err := filepath.Rel(instanceDir, path)
				if err != nil {
					return err
				}
				out = append(out, exportEntry{abs: path, rel: filepath.ToSlash(rel)})
				return nil
			})
			if err != nil {
				return nil, fmt.Errorf("instance: 遍历 %s 失败: %w", full, err)
			}
			continue
		}
		if !e.Type().IsRegular() {
			continue
		}
		out = append(out, exportEntry{abs: full, rel: filepath.ToSlash(name)})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].rel < out[b].rel })
	return out, nil
}

func addZipFile(zw *zip.Writer, ent exportEntry) error {
	info, err := os.Stat(ent.abs)
	if err != nil {
		return fmt.Errorf("instance: 读取 %s 失败: %w", ent.abs, err)
	}
	hdr, err := zip.FileInfoHeader(info)
	if err != nil {
		return fmt.Errorf("instance: 构造 zip 条目失败: %w", err)
	}
	hdr.Name = ent.rel
	hdr.Method = zip.Deflate
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return fmt.Errorf("instance: 创建 zip 条目 %s 失败: %w", ent.rel, err)
	}
	src, err := os.Open(ent.abs)
	if err != nil {
		return fmt.Errorf("instance: 打开 %s 失败: %w", ent.abs, err)
	}
	defer src.Close()
	if _, err := io.Copy(w, src); err != nil {
		return fmt.Errorf("instance: 写入 zip 条目 %s 失败: %w", ent.rel, err)
	}
	return nil
}
