package launch

import (
	"context"
	"fmt"

	"github.com/NoelOrin/kusa/internal/platform"
)

// GPUPreference 是平台 GPU 偏好能力接口的别名。
type GPUPreference = platform.GPUPreference

// ApplyGPU 按实例 GPU 偏好生成子进程环境变量。
//
// GPUAuto 直接返回原环境且不调用平台能力；其余偏好调用 provider.LaunchEnv
// 并把返回的变量追加到环境；平台不支持时原样传播 platform.ErrUnsupported。
func ApplyGPU(ctx context.Context, provider platform.GPUPreference, pref platform.GPUPref, env []string) ([]string, error) {
	switch pref {
	case platform.GPUAuto, "":
		return env, nil
	case platform.GPUHighPerf, platform.GPUIntegrated:
	default:
		return nil, fmt.Errorf("launch: GPU 偏好 %q 非法", pref)
	}
	if provider == nil {
		return nil, fmt.Errorf("launch: 应用 GPU 偏好失败: %w", platform.ErrUnsupported)
	}
	extra, err := provider.LaunchEnv(ctx, pref)
	if err != nil {
		return nil, fmt.Errorf("launch: 应用 GPU 偏好失败: %w", err)
	}
	out := make([]string, 0, len(env)+len(extra))
	out = append(out, env...)
	out = append(out, extra...)
	return out, nil
}
