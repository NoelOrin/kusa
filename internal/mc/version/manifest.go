// Package version 解析并合并 Minecraft 版本清单。
//
// 版本清单的核心是继承链：加载器版本（如 Fabric）的 JSON 带 inheritsFrom
// 指向原版，合并后得到完整的库与参数。合并规则按 Mojang 的约定实现，
// 顺序错误会导致 classpath 缺失或参数重复。
package version

// Manifest 是 version/<id>/<id>.json 的完整结构。
//
// 只声明 kusa 实际用到的字段；未知字段解析时忽略，不阻断开新版本。
type Manifest struct {
	ID           string `json:"id"`
	InheritsFrom string `json:"inheritsFrom,omitempty"`
	// GameVersion 是该清单对应的 Minecraft 版本（如 1.20.4 或 23w14a）。
	// kusa 在安装或合并加载器清单时写入，用于按版本选择启动参数；
	// 原版清单可以省略，解析继承链时由根版本补齐。
	GameVersion string      `json:"gameVersion,omitempty"`
	Type        string      `json:"type,omitempty"`
	MainClass   string      `json:"mainClass,omitempty"`
	Assets      string      `json:"assets,omitempty"`
	AssetIndex  *AssetIndex `json:"assetIndex,omitempty"`
	Libraries   []Library   `json:"libraries,omitempty"`
	Arguments   *Arguments  `json:"arguments,omitempty"`
	// LegacyArguments 是 1.13 之前的旧格式，不能与 Arguments 共存。
	LegacyArguments string       `json:"minecraftArguments,omitempty"`
	Downloads       Downloads    `json:"downloads,omitempty"`
	JavaVersion     *JavaVersion `json:"javaVersion,omitempty"`
}

// AssetIndex 指向资源索引文件。
type AssetIndex struct {
	ID   string `json:"id"`
	URL  string `json:"url"`
	SHA1 string `json:"sha1,omitempty"`
}

// Downloads 是版本核心文件的下载信息。
type Downloads struct {
	Client         *Artifact `json:"client,omitempty"`
	Server         *Artifact `json:"server,omitempty"`
	ClientMappings *Artifact `json:"client_mappings,omitempty"`
}

// Artifact 是一个可下载文件及其校验信息。
type Artifact struct {
	Path string `json:"path,omitempty"`
	URL  string `json:"url"`
	SHA1 string `json:"sha1,omitempty"`
	Size int64  `json:"size,omitempty"`
}

// Library 是一个库依赖。native 库带 classifiers，按平台取。
type Library struct {
	Name      string            `json:"name"`
	URL       string            `json:"url,omitempty"` // 旧清单自定义库根地址
	Downloads *LibraryDownloads `json:"downloads,omitempty"`
	Natives   map[string]string `json:"natives,omitempty"`
	Extract   *Extract          `json:"extract,omitempty"`
	Rules     []Rule            `json:"rules,omitempty"`
	Hint      string            `json:"hint,omitempty"` // "local" 表示纯本地库，不下载
}

// LibraryDownloads 区分主 jar 与 native。
type LibraryDownloads struct {
	Artifact    *Artifact            `json:"artifact,omitempty"`
	Classifiers map[string]*Artifact `json:"classifiers,omitempty"`
}

// Extract 指定解压时排除的条目。
type Extract struct {
	Exclude []string `json:"exclude,omitempty"`
}

// JavaVersion 声明运行该版本所需的 Java 主版本。
type JavaVersion struct {
	Component    string `json:"component"`
	MajorVersion int    `json:"majorVersion"`
}

// Arguments 是新格式的游戏与 JVM 参数，元素可为字符串或条件对象。
type Arguments struct {
	Game []Argument `json:"game,omitempty"`
	JVM  []Argument `json:"jvm,omitempty"`
}

// Argument 是一个参数项：要么是纯字符串，要么是带规则的字符串数组。
type Argument struct {
	// Value 在纯字符串形式下有效。
	Value string
	// Values 在对象形式下有效。
	Values []string
	// Rules 为该参数生效的条件；空表示无条件。
	Rules []Rule
}

// Rule 描述一个条件：action 为 allow 或 disallow。
type Rule struct {
	Action   string          `json:"action"`
	OS       *OSRule         `json:"os,omitempty"`
	Features map[string]bool `json:"features,omitempty"`
}

// OSRule 按操作系统与架构限定规则。
type OSRule struct {
	Name    string `json:"name,omitempty"`
	Arch    string `json:"arch,omitempty"`
	Version string `json:"version,omitempty"`
}
