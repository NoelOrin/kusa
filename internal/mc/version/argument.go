package version

import (
	"encoding/json"
	"fmt"
)

// UnmarshalJSON 处理参数项的两种形态：
//
//	"字符串"                    -> Value
//	{"value": [...], "rules": [...]} -> Values + Rules
func (a *Argument) UnmarshalJSON(data []byte) error {
	// 先看是不是纯字符串。
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		a.Value = s
		a.Values = nil
		a.Rules = nil
		return nil
	}

	var obj struct {
		Value []string `json:"value"`
		Rules []Rule   `json:"rules,omitempty"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return fmt.Errorf("version: 无法解析参数项 %s: %w", string(data), err)
	}
	a.Value = ""
	a.Values = obj.Value
	a.Rules = obj.Rules
	return nil
}

// MarshalJSON 写回与原格式一致的形态，便于合并后落盘。
func (a Argument) MarshalJSON() ([]byte, error) {
	if a.Values == nil && len(a.Rules) == 0 {
		return json.Marshal(a.Value)
	}
	return json.Marshal(struct {
		Value []string `json:"value"`
		Rules []Rule   `json:"rules,omitempty"`
	}{Value: a.Values, Rules: a.Rules})
}

// Strings 返回该参数展开后的字符串列表（不含规则求值）。
func (a Argument) Strings() []string {
	if a.Values == nil {
		if a.Value == "" {
			return nil
		}
		return []string{a.Value}
	}
	return a.Values
}
