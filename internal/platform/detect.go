package platform

import "runtime"

// Current 返回当前操作系统对应的 OS 实现。
//
// 每种平台各有一份 detect_<goos>.go 注册自己的实现，这里只按 GOOS 选择，
// 保证其他平台的实现文件不会因为构建约束缺失而编译失败。
func Current() OS {
	switch runtime.GOOS {
	case "windows":
		return windowsOS{}
	case "darwin":
		return darwinOS{}
	default:
		return unsupportedOS{name: runtime.GOOS}
	}
}
