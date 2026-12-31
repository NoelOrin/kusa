package modpack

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
)

type modpackZipEntry struct {
	src string
	rel string // 相对实例根目录（不含 overrides/ 前缀）
}

// Export 将实例的 mods/config 写成带 modrinth.index.json 的标准整合包，
// 文件放入 overrides/，使现有 modpack 导入链可直接还原。
// gameDir 是实例游戏目录；deps 写入清单的 dependencies 字段。
func Export(ctx context.Context, gameDir, name, dest string, deps map[string]string, onProgress func(done, total int, rel string)) error {
	destAbs, err := filepath.Abs(dest)
	if err != nil {
		return err
	}

	var entries []modpackZipEntry
	for _, sub := range []string{"mods", "config"} {
		root := filepath.Join(gameDir, sub)
		rootAbs, err := filepath.Abs(root)
		if err != nil {
			return err
		}
		if destAbs == rootAbs || strings.HasPrefix(destAbs, rootAbs+string(os.PathSeparator)) {
			return fmt.Errorf("modpack: 导出目标不能位于 %s 目录内", sub)
		}
		walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("modpack: 整合包导出不支持非普通文件 %s", path)
			}
			rel, err := filepath.Rel(gameDir, path)
			if err != nil {
				return err
			}
			entries = append(entries, modpackZipEntry{src: path, rel: filepath.ToSlash(rel)})
			return nil
		})
		if walkErr != nil && !os.IsNotExist(walkErr) {
			return walkErr
		}
	}

	index := map[string]any{
		"formatVersion": 1,
		"game":          "minecraft",
		"versionId":     "1.0.0",
		"name":          name,
		"files":         []any{},
		"dependencies":  deps,
	}
	manifest, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	part := dest + ".part"
	f, err := os.Create(part)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		_ = f.Close()
		if !ok {
			_ = os.Remove(part)
		}
	}()
	zw := zip.NewWriter(f)
	w, err := zw.Create("modrinth.index.json")
	if err != nil {
		_ = zw.Close()
		return err
	}
	if _, err := w.Write(manifest); err != nil {
		_ = zw.Close()
		return err
	}
	total := len(entries)
	for i, ent := range entries {
		if err := ctx.Err(); err != nil {
			_ = zw.Close()
			return err
		}
		if err := addModpackOverrideFile(zw, "overrides/"+ent.rel, ent.src); err != nil {
			_ = zw.Close()
			return err
		}
		if onProgress != nil {
			onProgress(i+1, total, ent.rel)
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(part, dest); err != nil {
		return err
	}
	ok = true
	return nil
}

func addModpackOverrideFile(zw *zip.Writer, zipPath, src string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	h, err := zw.CreateHeader(&zip.FileHeader{Name: zipPath, Method: zip.Deflate})
	if err != nil {
		return err
	}
	_, err = io.Copy(h, f)
	return err
}
