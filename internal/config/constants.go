package config

// 配置文件与目录名。
const (
	// FileName 是配置文件名。
	FileName = "config.json"
)

// 下载来源标识。新增来源时同时补下载实现与这里的登记。
const (
	SourceOfficial = "official"
	SourceMirrorCN = "mirror-cn"
)

var downloadSources = []string{SourceOfficial, SourceMirrorCN}

// 界面语言标识。
const (
	LangChinese = "zh-CN"
	LangEnglish = "en-US"
)

var languages = []string{LangChinese, LangEnglish}

// 全局内存分配模式。
const (
	// MemoryModeAuto 按系统内存与已启用模组自动计算。
	MemoryModeAuto = "auto"
	// MemoryModeManual 使用固定的手动内存值。
	MemoryModeManual = "manual"
)

var memoryModes = []string{MemoryModeAuto, MemoryModeManual}

// 手动内存与实例自定义内存的合法范围（MB）。
const (
	// MinMemoryMB 是最小堆内存。
	MinMemoryMB = 256
	// MaxMemoryMB 是最大堆内存。
	MaxMemoryMB = 65536
)
