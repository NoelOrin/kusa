// Package saves 扫描、读取与导入 Minecraft 存档。
//
// L1 只读取 level.dat 的基础元数据，不做复杂 NBT 编辑；
// 与具体实例布局解耦，调用方传入 saves/ 目录路径。
package saves

import (
	"errors"
	"fmt"
)

var (
	// ErrNotFound 表示存档目录不存在。
	ErrNotFound = errors.New("saves: 存档不存在")
	// ErrLevelDatMissing 表示目录或压缩包内没有 level.dat。
	ErrLevelDatMissing = errors.New("saves: 缺少 level.dat")
	// ErrCorruptNBT 表示 level.dat 内容损坏或字段类型不符。
	ErrCorruptNBT = errors.New("saves: level.dat 损坏")
	// ErrExists 表示目标存档已存在。
	ErrExists = errors.New("saves: 存档已存在")
)

// ScanError 是扫描过程中单个存档的失败记录，通过 errors.Join 汇集。
type ScanError struct {
	// Path 是出错的存档目录。
	Path string
	// Err 是底层错误。
	Err error
}

// Error 返回带路径的错误描述。
func (e *ScanError) Error() string {
	return fmt.Sprintf("saves: 存档 %s 异常: %v", e.Path, e.Err)
}

// Unwrap 暴露底层错误，供 errors.Is/As 判断。
func (e *ScanError) Unwrap() error { return e.Err }
