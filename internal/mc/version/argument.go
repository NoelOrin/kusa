package version

import (
	"encoding/json"
	"fmt"
)

// UnmarshalJSON 处理参数项的各种形态：
//
//	"字符串"                           -> Value
//	{"value": "字符串", "rules": [...]}  -> Values + Rules
//	{"value": [...], "rules": [...]}   -> Values + Rules
//
// Mojang 清单里对象形态的 value 既可能是字符串也可能是字符串数组，两种都要接受。
func (a *Argument) UnmarshalJSON(data []byte) error {
	// 先看是不是纯字符串。
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*a = Argument{Value: s}
		return nil
	}

	var obj struct {
		Value json.RawMessage `json:"value"`
		Rules []Rule          `json:"rules,omitempty"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return fmt.Errorf("version: 无法解析参数项 %s: %w", string(data), err)
	}
	if len(obj.Value) == 0 || string(obj.Value) == "null" {
		return fmt.Errorf("version: 参数项缺少 value: %s", string(data))
	}
	*a = Argument{Rules: obj.Rules}
	var single string
	if err := json.Unmarshal(obj.Value, &single); err == nil {
		a.Values = []string{single}
		return nil
	}
	if err := json.Unmarshal(obj.Value, &a.Values); err != nil {
		return fmt.Errorf("version: 无法解析参数项 %s: %w", string(data), err)
	}
	if a.Values == nil {
		return fmt.Errorf("version: 参数项 value 不能为空: %s", string(data))
	}
	return nil
}

// MarshalJSON 写回与原格式一致的形态，便于合并后落盘。
func (a Argument) MarshalJSON() ([]byte, error) {
	if a.Values == nil && len(a.Rules) == 0 {
		return json.Marshal(a.Value)
	}
	obj := struct {
		Value json.RawMessage `json:"value"`
		Rules []Rule          `json:"rules,omitempty"`
	}{Rules: a.Rules}
	switch len(a.Values) {
	case 0:
		obj.Value = json.RawMessage(`""`)
	case 1:
		obj.Value, _ = json.Marshal(a.Values[0])
	default:
		obj.Value, _ = json.Marshal(a.Values)
	}
	return json.Marshal(obj)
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
