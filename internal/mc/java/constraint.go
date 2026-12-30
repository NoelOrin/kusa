package java

import (
	"context"
	"fmt"
	"os"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/mc/version"
	"github.com/NoelOrin/kusa/internal/platform"
)

// Requirement 是版本清单声明的 Java 主版本需求。
type Requirement struct {
	// Component 是 Mojang 的 Java 组件名（如 java-runtime-gamma）。
	Component string
	// Major 是所需最低主版本。
	Major int
}

// RequirementFromManifest 从版本清单提取 Java 需求；清单未声明时返回 false。
func RequirementFromManifest(m version.Manifest) (Requirement, bool) {
	if m.JavaVersion == nil || m.JavaVersion.MajorVersion <= 0 {
		return Requirement{}, false
	}
	return Requirement{Component: m.JavaVersion.Component, Major: m.JavaVersion.MajorVersion}, true
}

// Satisfies 判断运行时是否满足最低主版本需求。
func Satisfies(rt Runtime, req Requirement) bool {
	return rt.MajorVersion >= req.Major
}

// Pick 按用户偏好与自动扫描选出满足需求的 Java。
//
// 全局配置 JavaPath 非空时只探测并校验它，不满足或不可用即报错，不回退到扫描；
// 否则扫描默认来源与 extraPaths，取最低满足版本。
func Pick(ctx context.Context, cfg config.Launcher, req Requirement, extraPaths ...string) (Runtime, error) {
	if cfg.JavaPath != "" {
		rt, err := probeManual(ctx, cfg.JavaPath, req)
		if err != nil {
			return Runtime{}, fmt.Errorf("java: 全局配置的 Java %q 不可用: %w", cfg.JavaPath, err)
		}
		return rt, nil
	}
	sources := NewDefaultSources(platform.Current())
	var dirs []string
	var files []string
	for _, p := range extraPaths {
		if info, err := os.Stat(p); err == nil {
			if info.IsDir() {
				dirs = append(dirs, p)
			} else {
				files = append(files, p)
			}
		} else {
			files = append(files, p)
		}
	}
	if len(dirs) > 0 {
		sources = append(sources, DirSource{Roots: dirs})
	}
	if len(files) > 0 {
		sources = append(sources, staticPathsSource{paths: files})
	}
	result, err := (Scanner{Sources: sources}).Scan(ctx)
	if err != nil {
		return Runtime{}, err
	}
	rt, err := Select(result.Runtimes, req.Major)
	if err != nil {
		return Runtime{}, fmt.Errorf("java: 自动选择 Java 失败: %w", err)
	}
	return rt, nil
}

func probeManual(ctx context.Context, path string, req Requirement) (Runtime, error) {
	if err := ctx.Err(); err != nil {
		return Runtime{}, fmt.Errorf("java: 探测已取消: %w", err)
	}
	rt, err := Probe(ctx, path)
	if err != nil {
		return Runtime{}, err
	}
	if !Satisfies(rt, req) {
		return Runtime{}, fmt.Errorf("%w: %s 是 Java %d，需要 %d 及以上", ErrNotFound, path, rt.MajorVersion, req.Major)
	}
	return rt, nil
}
