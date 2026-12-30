package saves

import "time"

// GameMode 是游戏模式。
type GameMode int

const (
	// GameModeSurvival 是生存模式。
	GameModeSurvival GameMode = iota
	// GameModeCreative 是创造模式。
	GameModeCreative
	// GameModeAdventure 是冒险模式。
	GameModeAdventure
	// GameModeSpectator 是旁观模式。
	GameModeSpectator
)

// Difficulty 是难度。
type Difficulty int

const (
	// DifficultyPeaceful 是和平难度。
	DifficultyPeaceful Difficulty = iota
	// DifficultyEasy 是简单难度。
	DifficultyEasy
	// DifficultyNormal 是普通难度。
	DifficultyNormal
	// DifficultyHard 是困难难度。
	DifficultyHard
)

// LevelData 是 level.dat 中的基础元数据。
type LevelData struct {
	// Name 是世界名称。
	Name string
	// DataVersion 是 Minecraft 数据格式版本。
	DataVersion int32
	// VersionName 是 1.9+ 的版本显示名（Data.Version.Name）。
	VersionName string
	// VersionID 是 Data.Version.Id 的字符串形式。
	VersionID string
	// GameMode 是默认游戏模式。
	GameMode GameMode
	// Difficulty 是难度。
	Difficulty Difficulty
	// Time 是世界总刻数。
	Time int64
	// DayTime 是当天刻数。
	DayTime int64
	// Seed 是世界种子。
	Seed int64
	// LastPlayed 是上次游玩的 Unix 毫秒时间戳。
	LastPlayed int64
	// Hardcore 表示是否极限模式。
	Hardcore bool
	// Icon 是 PNG 缩略图字节。
	Icon []byte
}

// Save 是一个存档的只读快照。
type Save struct {
	// ID 是存档目录名。
	ID string
	// Dir 是存档绝对路径。
	Dir string
	LevelData
	// SizeBytes 是目录内文件总大小。
	SizeBytes int64
	// ModTime 是存档目录的修改时间。
	ModTime time.Time
}
