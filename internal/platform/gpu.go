package platform

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// windowsGPUHint 检查 Windows 显卡列表后生成环境变量。
//
// Windows 的真实 GPU 偏好由 HKCU\Software\Microsoft\DirectX\UserGpuPreferences
// 按可执行文件配置 GPU 偏好；
// LaunchEnv 只追加环境变量，因此先验证显卡信息可用，再输出明确偏好提示。
func windowsGPUHint(ctx context.Context, pref GPUPref) ([]string, error) {
	if err := guardOS("windows"); err != nil {
		return nil, err
	}
	info, err := windowsHardware(ctx)
	if err != nil {
		return nil, err
	}
	if len(info.GPU) == 0 {
		return nil, ErrUnsupported
	}
	return []string{"KUSA_GPU_PREFERENCE=" + string(pref)}, nil
}

// darwinGPUHint 通过 system_profiler 检查显卡后生成环境变量。
func darwinGPUHint(ctx context.Context, pref GPUPref) ([]string, error) {
	if err := guardOS("darwin"); err != nil {
		return nil, err
	}
	out, err := runCommandOutput(ctx, 5*time.Second, "system_profiler", "SPDisplaysDataType")
	if err != nil {
		return nil, fmt.Errorf("platform: 探测 GPU: %w", err)
	}
	if !strings.Contains(out, "Chipset Model:") {
		return nil, ErrUnsupported
	}
	return []string{"KUSA_GPU_PREFERENCE=" + string(pref)}, nil
}

// gpuLaunchEnv 校验并返回指定平台的 GPU 偏好环境变量。
func gpuLaunchEnv(goos string, ctx context.Context, pref GPUPref) ([]string, error) {
	if err := guardOS(goos); err != nil {
		return nil, err
	}
	if err := validateGPUPref(pref); err != nil {
		return nil, err
	}
	if pref == GPUAuto {
		return nil, nil
	}
	switch goos {
	case "windows":
		return windowsGPUHint(ctx, pref)
	case "darwin":
		return darwinGPUHint(ctx, pref)
	default:
		return nil, ErrUnsupported
	}
}
