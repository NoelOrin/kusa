package config

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/NoelOrin/kusa/internal/theme"
)

// Parse 解析导入的配置 JSON：以默认值为底、拒绝未知字段并校验。
func Parse(body []byte) (Launcher, error) {
	cfg := Default()
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(body, &keys); err != nil {
		return Launcher{}, fmt.Errorf("config: 解析导入内容失败: %w", err)
	}
	if _, ok := keys["theme"]; ok {
		cfg.Theme = theme.Theme{}
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Launcher{}, fmt.Errorf("config: 解析导入内容失败: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return Launcher{}, fmt.Errorf("config: 导入配置校验失败: %w", err)
	}
	return cfg, nil
}
