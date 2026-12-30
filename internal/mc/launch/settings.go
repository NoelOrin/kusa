package launch

// Defaults 是全局默认启动参数。
type Defaults struct {
	// ExtraJVM 是额外 JVM 参数。
	ExtraJVM []string
	// ExtraGame 是额外游戏参数。
	ExtraGame []string
	// WindowWidth 与 WindowHeight 是窗口尺寸；0 表示使用游戏默认。
	WindowWidth  int
	WindowHeight int
	// Fullscreen 表示以全屏启动。
	Fullscreen bool
	// AutoJoinServer 是启动后自动进入的服务器地址 host[:port]；空表示不自动进入。
	AutoJoinServer string
}

// Overrides 是实例级启动覆盖。
//
// 窗口尺寸为零、参数为空、Fullscreen 为 nil 时表示继承全局默认；
// 非零值覆盖全局。内存由调用方按实例/全局策略解析后直接传入 Options，
// 不在这里合并，避免两套内存语义。
type Overrides struct {
	ExtraJVM     []string
	ExtraGame    []string
	WindowWidth  int
	WindowHeight int
	Fullscreen   *bool
	// AutoJoinServer 为空时继承全局默认。
	AutoJoinServer string
}

// Merge 按「实例非零覆盖全局，零值继承」合并出实际启动参数。
//
// 返回的切片是新副本，调用方可安全修改。
func Merge(defaults Defaults, o Overrides) Defaults {
	merged := Defaults{
		ExtraJVM:       append([]string(nil), defaults.ExtraJVM...),
		ExtraGame:      append([]string(nil), defaults.ExtraGame...),
		WindowWidth:    defaults.WindowWidth,
		WindowHeight:   defaults.WindowHeight,
		Fullscreen:     defaults.Fullscreen,
		AutoJoinServer: defaults.AutoJoinServer,
	}
	if len(o.ExtraJVM) > 0 {
		merged.ExtraJVM = append([]string(nil), o.ExtraJVM...)
	}
	if len(o.ExtraGame) > 0 {
		merged.ExtraGame = append([]string(nil), o.ExtraGame...)
	}
	if o.WindowWidth > 0 {
		merged.WindowWidth = o.WindowWidth
	}
	if o.WindowHeight > 0 {
		merged.WindowHeight = o.WindowHeight
	}
	if o.Fullscreen != nil {
		merged.Fullscreen = *o.Fullscreen
	}
	if o.AutoJoinServer != "" {
		merged.AutoJoinServer = o.AutoJoinServer
	}
	return merged
}
