package comp

import (
	"context"
	"fmt"
	"strings"

	"github.com/NoelOrin/kusa/internal/net"
	"github.com/NoelOrin/kusa/internal/net/sources"
)

// depKey 是依赖图中一个资源项目的唯一身份。
type depKey struct {
	source Source
	id     string
}

// ResolveDependencies 从 target 的依赖出发递归解析 required 依赖，生成下载计划。
//
// 规则：required 入队；optional 在 IncludeOptional 为真时纳入，否则产出跳过警告；
// embedded 忽略；incompatible 命中已安装集合时报错；环依赖返回 ErrDependencyCycle；
// 已安装文件按 SHA1/SHA512/Murmur2 去重。ctx 取消立即停止。
func (c *Client) ResolveDependencies(ctx context.Context, target File, opts DepOptions) (InstallPlan, error) {
	if err := ctx.Err(); err != nil {
		return InstallPlan{}, fmt.Errorf("comp: 解析依赖已取消: %w", err)
	}
	if err := target.Validate(); err != nil {
		return InstallPlan{}, err
	}
	plan := InstallPlan{}
	seenFiles := map[string]bool{target.ID: true}
	if !installedMatch(target, opts.Installed) {
		plan.Files = append(plan.Files, target)
	}
	state := make(map[depKey]int)

	var walk func(dep Dependency) error
	walk = func(dep Dependency) error {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("comp: 解析依赖已取消: %w", err)
		}
		switch dep.Type {
		case DepEmbedded:
			return nil
		case DepOptional:
			if !opts.IncludeOptional {
				plan.Warnings = append(plan.Warnings, Warning{
					Code: WarningOptionalSkipped,
					Args: []string{string(dep.Source), dependencyRef(dep)},
				})
				return nil
			}
		case DepRequired:
		case DepIncompatible:
			if len(opts.Installed) == 0 {
				return nil
			}
			for _, installed := range opts.Installed {
				if dep.FileID != "" && installed.ID == dep.FileID {
					return fmt.Errorf("comp: 不兼容依赖 %s 已安装", dependencyRef(dep))
				}
			}
			f, err := c.resolveDependencyFile(ctx, dep, opts)
			if err != nil {
				return err
			}
			if installedMatch(f, opts.Installed) {
				return fmt.Errorf("comp: 不兼容依赖 %s 已安装", dependencyRef(dep))
			}
			return nil
		default:
			return fmt.Errorf("comp: 未知依赖类型 %q: %w", dep.Type, ErrInvalid)
		}

		if !dep.Source.Valid() {
			return fmt.Errorf("comp: 依赖缺少合法来源 %q: %w", dep.Source, ErrInvalid)
		}
		key := dependencyKey(dep)
		if key.id == "" {
			return fmt.Errorf("comp: 依赖缺少项目与文件标识: %w", ErrInvalid)
		}
		if state[key] == 1 {
			return fmt.Errorf("comp: 依赖 %s 出现环: %w", dependencyRef(dep), ErrDependencyCycle)
		}
		if state[key] == 2 {
			return nil
		}
		state[key] = 1
		file, err := c.resolveDependencyFile(ctx, dep, opts)
		if err != nil {
			return err
		}
		if file.ID == target.ID {
			return fmt.Errorf("comp: 依赖 %s 指回目标文件: %w", dependencyRef(dep), ErrDependencyCycle)
		}
		if seenFiles[file.ID] {
			state[key] = 2
			return nil
		}
		seenFiles[file.ID] = true
		if !installedMatch(file, opts.Installed) {
			plan.Files = append(plan.Files, file)
		}
		for _, child := range file.Dependencies {
			if err := walk(child); err != nil {
				return err
			}
		}
		state[key] = 2
		return nil
	}

	for _, dep := range target.Dependencies {
		if err := walk(dep); err != nil {
			return InstallPlan{}, err
		}
	}

	plan.Tasks = make([]net.Task, 0, len(plan.Files))
	for _, file := range plan.Files {
		plan.Tasks = append(plan.Tasks, net.Task{
			URL:     file.URL,
			Sources: sources.For(sources.KindAuto, file.URL, c.cfg.PreferMojang),
			SHA1:    file.SHA1,
			Size:    file.Size,
		})
	}
	return plan, nil
}

// dependencyKey 以 ProjectID 优先、FileID 兜底作为依赖节点身份。
func dependencyKey(dep Dependency) depKey {
	id := dep.ProjectID
	if id == "" {
		id = dep.FileID
	}
	return depKey{source: dep.Source, id: id}
}

// dependencyRef 生成用于错误/警告信息的依赖引用文本。
func dependencyRef(dep Dependency) string {
	id := dep.ProjectID
	if id == "" {
		id = dep.FileID
	}
	return string(dep.Source) + ":" + id
}

// installedMatch 报告文件是否与任一已安装文件的哈希相同。
func installedMatch(file File, installed []File) bool {
	for _, inst := range installed {
		if (file.SHA1 != "" && strings.EqualFold(file.SHA1, inst.SHA1)) ||
			(file.SHA512 != "" && strings.EqualFold(file.SHA512, inst.SHA512)) ||
			(file.Murmur2 != "" && file.Murmur2 == inst.Murmur2) {
			return true
		}
	}
	return false
}

// resolveDependencyFile 解析单个依赖引用：带 FileID 时精确取文件，否则按条件取最新匹配文件。
func (c *Client) resolveDependencyFile(ctx context.Context, dep Dependency, opts DepOptions) (File, error) {
	if !dep.Source.Valid() {
		return File{}, fmt.Errorf("comp: 依赖缺少合法来源 %q: %w", dep.Source, ErrInvalid)
	}
	if dep.FileID != "" {
		var (
			file File
			err  error
		)
		switch dep.Source {
		case Modrinth:
			file, err = c.modrinthVersion(ctx, dep.FileID)
		case CurseForge:
			file, err = c.curseForgeFileByID(ctx, dep.FileID)
		}
		if err != nil {
			return File{}, err
		}
		if err := file.Validate(); err != nil {
			return File{}, err
		}
		return file, nil
	}
	if dep.ProjectID == "" {
		return File{}, fmt.Errorf("comp: 依赖缺少项目标识: %w", ErrInvalid)
	}
	files, err := c.Files(ctx, dep.Source, dep.ProjectID, FileFilter{GameVersion: opts.GameVersion, Loader: opts.Loader})
	if err != nil {
		return File{}, err
	}
	if len(files) == 0 {
		return File{}, fmt.Errorf("comp: 项目 %s 没有匹配 %s/%s 的文件: %w", dep.ProjectID, opts.GameVersion, opts.Loader, ErrNotFound)
	}
	if err := files[0].Validate(); err != nil {
		return File{}, err
	}
	return files[0], nil
}
