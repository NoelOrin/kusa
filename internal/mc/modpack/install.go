package modpack

import (
	"archive/zip"
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/NoelOrin/kusa/internal/mc/install"
	dl "github.com/NoelOrin/kusa/internal/net"
)

// installPack 是 Install 的实现，按版本/加载器、远程文件、覆盖文件顺序执行并可断点恢复。
func installPack(ctx context.Context, archive string, m Manifest, opts Options) error {
	if err := Validate(m); err != nil {
		return err
	}
	if strings.TrimSpace(opts.InstanceDir) == "" {
		return fmt.Errorf("modpack: 缺少实例目录")
	}
	env := opts.Env
	if env == "" {
		env = "client"
	}
	if env != "client" && env != "server" {
		return fmt.Errorf("%w: 安装环境 %q 无效", ErrInvalidPack, opts.Env)
	}

	identity := manifestIdentity(m)
	st, err := readState(opts.InstanceDir)
	if err != nil {
		return err
	}
	if st.Identity == "" {
		st.Identity = identity
	} else if st.Identity != identity {
		return fmt.Errorf("%w: 整合包清单与已有断点状态不一致", ErrInvalidPack)
	}
	emit := func(p Progress) {
		if opts.OnProgress != nil {
			opts.OnProgress(p)
		}
	}

	// 1. 安装 Minecraft 版本与加载器。
	if !st.isCompleted("version") {
		if opts.Installer == nil {
			return fmt.Errorf("modpack: 未注入 GameInstaller")
		}
		var mu sync.Mutex
		report := func(p install.Progress) {
			mu.Lock()
			defer mu.Unlock()
			emit(Progress{Step: "version", Done: p.Done, Total: p.Total, Name: m.MCVersion})
		}
		if err := opts.Installer.InstallVersion(ctx, m.MCVersion, m.LoaderID, m.LoaderVersion, report); err != nil {
			return fmt.Errorf("modpack: 安装游戏版本 %s 失败: %w", m.MCVersion, err)
		}
		st.markCompleted("version")
		if err := writeState(opts.InstanceDir, st); err != nil {
			return err
		}
	}

	// 2. 下载远程文件。
	entries := make([]FileEntry, 0, len(m.Files))
	for _, f := range m.Files {
		if f.Env != "" && f.Env != env {
			continue
		}
		entries = append(entries, f)
	}
	total := len(entries)
	for i, f := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		dest, err := OverridePath(opts.InstanceDir, f.Path)
		if err != nil {
			return err
		}
		clean := filepath.ToSlash(path.Clean(f.Path))
		key := "download:" + clean
		if !(st.isCompleted(key) && verifyFile(dest, f.SHA1, f.Size)) {
			url := f.URL
			sha1Hex := f.SHA1
			if url == "" {
				if opts.Resolver == nil {
					return fmt.Errorf("modpack: 文件 %s 需要 FileResolver", f.Path)
				}
				resolvedURL, resolvedSHA1, err := opts.Resolver.ResolveFile(ctx, f.ProjectID, f.FileID)
				if err != nil {
					return fmt.Errorf("modpack: 解析文件 %s (project=%s file=%s) 失败: %w", f.Path, f.ProjectID, f.FileID, err)
				}
				if resolvedURL == "" {
					return fmt.Errorf("%w: 文件 %s 的解析结果缺少下载地址", ErrInvalidPack, f.Path)
				}
				if sha1Hex == "" {
					sha1Hex = resolvedSHA1
				} else if resolvedSHA1 != "" && !strings.EqualFold(resolvedSHA1, sha1Hex) {
					return fmt.Errorf("%w: 文件 %s 的校验和与解析结果不一致", ErrInvalidPack, f.Path)
				}
				url = resolvedURL
			}
			if opts.Downloader == nil {
				return fmt.Errorf("modpack: 未注入 Downloader")
			}
			task := dl.Task{URL: url, Dest: dest, SHA1: sha1Hex, Size: f.Size}
			if err := opts.Downloader.Download(ctx, task); err != nil {
				return fmt.Errorf("modpack: 下载 %s 失败 (project=%s file=%s url=%s): %w", f.Path, f.ProjectID, f.FileID, url, err)
			}
			st.markCompleted(key)
			if err := writeState(opts.InstanceDir, st); err != nil {
				return err
			}
		}
		emit(Progress{Step: "download", Done: i + 1, Total: total, Name: f.Path})
	}
	if total > 0 && !st.isCompleted("download") {
		st.markCompleted("download")
		if err := writeState(opts.InstanceDir, st); err != nil {
			return err
		}
	}

	// 3. 解包覆盖文件。
	if len(m.Overrides) > 0 {
		zr, err := zip.OpenReader(archive)
		if err != nil {
			return fmt.Errorf("%w: 打开压缩包失败: %v", ErrInvalidPack, err)
		}
		defer zr.Close()
		byName := make(map[string]*zip.File, len(zr.File))
		for _, f := range zr.File {
			byName[normalizeEntry(f.Name)] = f
		}
		ovTotal := len(m.Overrides)
		for i, o := range m.Overrides {
			if err := ctx.Err(); err != nil {
				return err
			}
			clean, err := cleanRelPath(o.Dest)
			if err != nil {
				return fmt.Errorf("%w: %v", ErrInvalidPack, err)
			}
			dest, err := OverridePath(opts.InstanceDir, clean)
			if err != nil {
				return err
			}
			key := "override:" + clean
			if st.isCompleted(key) {
				if _, err := os.Stat(dest); err == nil {
					emit(Progress{Step: "overrides", Done: i + 1, Total: ovTotal, Name: o.Dest})
					continue
				}
			}
			if _, err := os.Stat(dest); err == nil {
				if !opts.Overwrite {
					return fmt.Errorf("%w: %s", ErrConflict, o.Dest)
				}
			} else if !os.IsNotExist(err) {
				return fmt.Errorf("modpack: 检查覆盖目标 %s 失败: %w", o.Dest, err)
			}
			src, ok := byName[normalizeEntry(o.Source)]
			if !ok || src.FileInfo().IsDir() {
				return fmt.Errorf("%w: 压缩包缺少覆盖条目 %q", ErrInvalidPack, o.Source)
			}
			if err := extractOverride(src, dest); err != nil {
				return fmt.Errorf("modpack: 解包覆盖文件 %s 失败: %w", o.Dest, err)
			}
			st.markCompleted(key)
			if err := writeState(opts.InstanceDir, st); err != nil {
				return err
			}
			emit(Progress{Step: "overrides", Done: i + 1, Total: ovTotal, Name: o.Dest})
		}
		if !st.isCompleted("overrides") {
			st.markCompleted("overrides")
			if err := writeState(opts.InstanceDir, st); err != nil {
				return err
			}
		}
	}
	return nil
}
