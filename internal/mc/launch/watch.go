package launch

import "strings"

// 日志监控阶段标识；按 PCL 启动监控的推进顺序排列。
const (
	// StageStarting 是进程已拉起、等待首行日志。
	StageStarting = "starting"
	// StageLogSeen 表示已出现日志输出。
	StageLogSeen = "log_seen"
	// StageUserSet 表示游戏用户已设置。
	StageUserSet = "user_set"
	// StageLwjgl 表示 LWJGL 版本已确认。
	StageLwjgl = "lwjgl"
	// StageOpenAL 表示 OpenAL 已加载（或 SoundSystem 开始启动）。
	StageOpenAL = "openal"
	// StageTextures 表示材质已加载。
	StageTextures = "textures"
)

// StageDetector 从游戏日志行推进启动阶段，按顺序只上报一次。
//
// 它是纯状态机：不读写文件、不发事件，便于单测；会话层负责把返回的阶段发布出去。
type StageDetector struct {
	stage int
}

// Feed 喂入一行脱敏后的日志；若推进到新阶段则返回阶段标识，否则返回空串。
func (d *StageDetector) Feed(line string) string {
	next := ""
	switch {
	case d.stage < 1:
		next = StageLogSeen
	case d.stage < 2 && strings.Contains(line, "Setting user:"):
		next = StageUserSet
	case d.stage < 3 && strings.Contains(strings.ToLower(line), "lwjgl version"):
		next = StageLwjgl
	case d.stage < 4 && (strings.Contains(line, "OpenAL initialized") || strings.Contains(line, "Starting up SoundSystem")):
		next = StageOpenAL
	case d.stage < 5 && ((strings.Contains(line, "Created") && strings.Contains(line, "textures") && strings.Contains(line, "-atlas")) ||
		strings.Contains(line, "Found animation info")):
		next = StageTextures
	}
	switch next {
	case StageLogSeen:
		d.stage = 1
	case StageUserSet:
		d.stage = 2
	case StageLwjgl:
		d.stage = 3
	case StageOpenAL:
		d.stage = 4
	case StageTextures:
		d.stage = 5
	}
	return next
}
