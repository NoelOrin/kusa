// Package comp 负责 Modrinth 与 CurseForge 资源项目的检索、版本文件、依赖解析、
// 收藏、元数据缓存与下载编排。
//
// 文件下载统一委托 net.Downloader；CurseForge API key 经 KeyProvider 注入，
// 默认实现经 store.PutSecret/GetSecret 加密存取，不保存明文。
package comp

import "errors"

var (
	// ErrAPIKeyMissing 表示未配置 CurseForge API key，调用方应提示配置入口。
	ErrAPIKeyMissing = errors.New("comp: 未配置 CurseForge API key")
	// ErrNotFound 表示资源项目、文件或链接无法解析。
	ErrNotFound = errors.New("comp: 资源项目或文件不存在")
	// ErrDependencyCycle 表示依赖图中出现环。
	ErrDependencyCycle = errors.New("comp: 依赖出现环")
	// ErrRateLimited 表示上游接口在重试后仍返回限流。
	ErrRateLimited = errors.New("comp: 上游接口限流")
	// ErrInvalid 表示入参或上游返回的数据不满足约束。
	ErrInvalid = errors.New("comp: 非法输入")
	// ErrUnsupported 表示资源源不支持所请求的项目类型或能力。
	ErrUnsupported = errors.New("comp: 资源源不支持该操作")
)
