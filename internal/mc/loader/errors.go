package loader

import "errors"

// 域 sentinel error。
var (
	// ErrUnsupported 表示该加载器或游戏版本不受支持。
	ErrUnsupported = errors.New("loader: 该加载器或游戏版本不受支持")
	// ErrNotFound 表示未找到匹配的加载器版本。
	ErrNotFound = errors.New("loader: 未找到匹配的加载器版本")
	// ErrInstallerFailed 表示官方安装器执行失败。
	ErrInstallerFailed = errors.New("loader: 官方安装器执行失败")
	// ErrInvalidProfile 表示生成的版本清单非法。
	ErrInvalidProfile = errors.New("loader: 生成的版本清单非法")
)
