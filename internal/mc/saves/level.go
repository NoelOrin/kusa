package saves

import (
	"fmt"
	"strconv"
)

// ParseLevel 从 level.dat 的 NBT 根标签提取基础元数据。
//
// 可选字段缺省取零值；已存在但类型不符的字段返回 ErrCorruptNBT。
func ParseLevel(root map[string]any) (LevelData, error) {
	data, ok := root["Data"].(map[string]any)
	if !ok {
		return LevelData{}, fmt.Errorf("saves: 缺少 Data 复合标签: %w", ErrCorruptNBT)
	}
	var out LevelData
	if v, ok := data["LevelName"]; ok {
		s, ok := v.(string)
		if !ok {
			return LevelData{}, fmt.Errorf("saves: LevelName 类型非法: %w", ErrCorruptNBT)
		}
		out.Name = s
	}
	if v, ok := data["DataVersion"]; ok {
		n, ok := v.(int32)
		if !ok {
			return LevelData{}, fmt.Errorf("saves: DataVersion 类型非法: %w", ErrCorruptNBT)
		}
		out.DataVersion = n
	}
	if v, ok := data["GameMode"]; ok {
		n, ok := v.(int32)
		if !ok {
			return LevelData{}, fmt.Errorf("saves: GameMode 类型非法: %w", ErrCorruptNBT)
		}
		out.GameMode = GameMode(n)
	}
	if v, ok := data["Difficulty"]; ok {
		n, ok := v.(int32)
		if !ok {
			return LevelData{}, fmt.Errorf("saves: Difficulty 类型非法: %w", ErrCorruptNBT)
		}
		out.Difficulty = Difficulty(n)
	}
	for _, field := range []struct {
		key string
		dst *int64
	}{
		{"Time", &out.Time},
		{"DayTime", &out.DayTime},
		{"Seed", &out.Seed},
		{"LastPlayed", &out.LastPlayed},
	} {
		if v, ok := data[field.key]; ok {
			n, ok := v.(int64)
			if !ok {
				return LevelData{}, fmt.Errorf("saves: %s 类型非法: %w", field.key, ErrCorruptNBT)
			}
			*field.dst = n
		}
	}
	if v, ok := data["Hardcore"]; ok {
		n, ok := v.(int8)
		if !ok {
			return LevelData{}, fmt.Errorf("saves: Hardcore 类型非法: %w", ErrCorruptNBT)
		}
		out.Hardcore = n != 0
	}
	if v, ok := data["Version"]; ok {
		version, ok := v.(map[string]any)
		if !ok {
			return LevelData{}, fmt.Errorf("saves: Version 类型非法: %w", ErrCorruptNBT)
		}
		if n, ok := version["Name"]; ok {
			s, ok := n.(string)
			if !ok {
				return LevelData{}, fmt.Errorf("saves: Version.Name 类型非法: %w", ErrCorruptNBT)
			}
			out.VersionName = s
		}
		if id, ok := version["Id"]; ok {
			switch x := id.(type) {
			case int32:
				out.VersionID = strconv.FormatInt(int64(x), 10)
			case string:
				out.VersionID = x
			default:
				return LevelData{}, fmt.Errorf("saves: Version.Id 类型非法: %w", ErrCorruptNBT)
			}
		}
	}
	if v, ok := data["Icon"]; ok {
		icon, ok := v.(map[string]any)
		if !ok {
			return LevelData{}, fmt.Errorf("saves: Icon 类型非法: %w", ErrCorruptNBT)
		}
		if raw, ok := icon["id"]; ok {
			b, ok := raw.([]byte)
			if !ok {
				return LevelData{}, fmt.Errorf("saves: Icon.id 类型非法: %w", ErrCorruptNBT)
			}
			out.Icon = b
		}
	}
	return out, nil
}
