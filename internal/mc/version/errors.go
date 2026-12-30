package version

import "errors"

// 版本解析域的 sentinel error，供上层用 errors.Is 判定失败类别。
var (
	// ErrNotFound 表示版本、清单或资源索引不存在。
	ErrNotFound = errors.New("version: 版本或清单不存在")
	// ErrCycle 表示继承链成环。
	ErrCycle = errors.New("version: 继承链成环")
	// ErrInvalidManifest 表示清单或索引文件格式非法。
	ErrInvalidManifest = errors.New("version: 清单格式非法")
	// ErrUnsupportedOS 表示清单或 native 规则不支持当前操作系统。
	ErrUnsupportedOS = errors.New("version: 不支持的操作系统")
)
