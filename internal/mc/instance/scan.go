package instance

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Scan 扫描 instancesRoot 下的全部实例。
//
// 坏实例（缺 instance.json 或内容非法）不会被静默跳过，而是连同已解析的
// 有效实例一起返回，错误链包含 ErrCorruptMetadata。结果按 Name 排序。
func (m *Manager) Scan(ctx context.Context) ([]Instance, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("instance: 扫描已取消: %w", err)
	}
	roots, err := m.Roots()
	if err != nil {
		return nil, err
	}
	valid := make([]Instance, 0)
	seen := map[string]bool{}
	var issues []error
	for _, root := range roots {
		entries, readErr := os.ReadDir(root)
		if readErr != nil {
			if os.IsNotExist(readErr) {
				continue
			}
			issues = append(issues, fmt.Errorf("instance: 读取 %s 失败: %w", root, readErr))
			continue
		}
		for _, e := range entries {
			if err := ctx.Err(); err != nil {
				return valid, fmt.Errorf("instance: 扫描已取消: %w", err)
			}
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || sharedDirNames[e.Name()] || seen[e.Name()] {
				continue
			}
			dir := filepath.Join(root, e.Name())
			inst, metaErr := m.readMeta(dir, e.Name())
			if metaErr != nil {
				issues = append(issues, fmt.Errorf("instance: 目录 %q: %w", e.Name(), metaErr))
				continue
			}
			seen[e.Name()] = true
			valid = append(valid, inst)
		}
	}
	sort.Slice(valid, func(a, b int) bool { return valid[a].Name < valid[b].Name })
	if len(issues) > 0 {
		return valid, fmt.Errorf("instance: %w: %w", ErrCorruptMetadata, errors.Join(issues...))
	}
	return valid, nil
}

// versionPairPattern 抓取 VersionID 里的主版本.次版本，兼容 "fabric-1.20.1" 这类前缀。
var versionPairPattern = regexp.MustCompile(`(\d+)\.(\d+)`)

// AutoCategorize 按主版本与是否隔离生成分组（纯函数）。
//
// knownVersions 是调用方从版本目录得到的已知版本 id；能匹配时以它为准，
// 否则从 VersionID 中提取版本对，仍无法识别归入 unknown。分组内实例名排序。
func AutoCategorize(insts []Instance, knownVersions []string) map[string][]string {
	groups := make(map[string][]string)
	for _, inst := range insts {
		key := versionGroupKey(inst.VersionID, knownVersions)
		scope := "shared"
		if inst.Isolated {
			scope = "isolated"
		}
		name := key + "/" + scope
		groups[name] = append(groups[name], inst.Name)
	}
	for _, names := range groups {
		sort.Strings(names)
	}
	return groups
}

func versionGroupKey(versionID string, knownVersions []string) string {
	for _, known := range knownVersions {
		if versionID == known {
			if m := versionPairPattern.FindStringSubmatch(known); m != nil {
				return m[1] + "." + m[2]
			}
		}
	}
	if m := versionPairPattern.FindStringSubmatch(versionID); m != nil {
		return m[1] + "." + m[2]
	}
	return "unknown"
}

// Sort 按策略返回实例的排序副本（不修改输入）。
//
// 策略：name 按名称升序；updated 按更新时间降序；version 按版本 id 升序。
func Sort(insts []Instance, strategy string) []Instance {
	out := make([]Instance, len(insts))
	copy(out, insts)
	switch strategy {
	case "updated":
		sort.SliceStable(out, func(a, b int) bool {
			if out[a].UpdatedAt.Equal(out[b].UpdatedAt) {
				return out[a].Name < out[b].Name
			}
			return out[a].UpdatedAt.After(out[b].UpdatedAt)
		})
	case "version":
		sort.SliceStable(out, func(a, b int) bool {
			if out[a].VersionID == out[b].VersionID {
				return out[a].Name < out[b].Name
			}
			return out[a].VersionID < out[b].VersionID
		})
	default:
		sort.SliceStable(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	}
	return out
}
