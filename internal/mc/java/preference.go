package java

import (
	"context"
	"fmt"
)

// ResolvePreference 按「实例手选 > 全局配置 > 自动扫描」选出 Java。
//
// 手选路径不可用或不满足需求时返回明确错误，不回退到其他来源；
// 自动选择失败时保留 ErrNotFound 语义供调用方引导下载。
func ResolvePreference(ctx context.Context, instanceJavaPath, globalJavaPath string, req Requirement, result ScanResult) (Runtime, error) {
	chosen := instanceJavaPath
	source := "实例"
	if chosen == "" {
		chosen = globalJavaPath
		source = "全局配置"
	}
	if chosen != "" {
		rt, err := probeManual(ctx, chosen, req)
		if err != nil {
			return Runtime{}, fmt.Errorf("java: %s指定的 Java %q 不可用: %w", source, chosen, err)
		}
		return rt, nil
	}
	rt, err := Select(result.Runtimes, req.Major)
	if err != nil {
		return Runtime{}, fmt.Errorf("java: 自动选择 Java 失败: %w", err)
	}
	return rt, nil
}
