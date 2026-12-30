package install

import "errors"

// 安装域的 sentinel error，供上层用 errors.Is 判定失败类别。
var (
	// ErrIncompatible 表示加载器或附属组件组合物理互斥，必须拒绝安装。
	ErrIncompatible = errors.New("install: 加载器组合不兼容")
	// ErrInstallFailed 表示安装管线阶段执行失败或取消。
	ErrInstallFailed = errors.New("install: 安装失败")
	// ErrCheckpointCorrupt 表示安装检查点文件损坏。
	ErrCheckpointCorrupt = errors.New("install: 安装检查点损坏")
)
