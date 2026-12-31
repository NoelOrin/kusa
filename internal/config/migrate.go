package config

import (
	"encoding/json"
	"fmt"

	"github.com/NoelOrin/kusa/internal/theme"
)

// migrate 是旧配置迁移的唯一入口。
//
// 旧版 theme 为字符串（主题名），升级为 theme.Theme 对象 {name: 旧值}；
// 空字符串对应默认主题。迁移发生前先把原始内容写为 .bak，
// 校验或落盘失败时备份仍在，不会静默重置用户配置。
func migrate(root string, data []byte) ([]byte, bool, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, false, fmt.Errorf("config: 解析 %s 失败: %w", FileName, err)
	}
	legacy, ok := raw["theme"]
	if !ok {
		return data, false, nil
	}
	var name string
	if err := json.Unmarshal(legacy, &name); err != nil {
		// theme 已是对象或其他新格式，交给后续严格解码处理。
		return data, false, nil //nolint:nilerr // 非旧格式字符串，交给后续严格解码
	}

	if err := writeFileAtomic(root, FileName+".bak", data, 0o600); err != nil {
		return nil, false, fmt.Errorf("config: 迁移前备份失败: %w", err)
	}

	var spec any = map[string]string{"name": name}
	if name == "" {
		spec = theme.Launcher()
	}
	replacement, err := json.Marshal(spec)
	if err != nil {
		return nil, false, fmt.Errorf("config: 构造迁移主题失败: %w", err)
	}
	raw["theme"] = replacement
	out, err := json.Marshal(raw)
	if err != nil {
		return nil, false, fmt.Errorf("config: 生成迁移配置失败: %w", err)
	}
	return out, true, nil
}
