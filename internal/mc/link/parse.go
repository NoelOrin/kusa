package link

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
)

// colorCodes 是 Minecraft 文本组件颜色名到 § 样式码的映射。
var colorCodes = map[string]string{
	"black":        "0",
	"dark_blue":    "1",
	"dark_green":   "2",
	"dark_aqua":    "3",
	"dark_red":     "4",
	"dark_purple":  "5",
	"gold":         "6",
	"gray":         "7",
	"dark_gray":    "8",
	"blue":         "9",
	"green":        "a",
	"aqua":         "b",
	"red":          "c",
	"light_purple": "d",
	"yellow":       "e",
	"white":        "f",
}

// ParseMOTD 把状态响应中的 description 归一为带 § 样式码的纯文本。
//
// 支持字符串、文本组件对象（text/extra/color/bold/italic/underline/strikethrough）
// 与组件数组；无法识别的内容返回空串。
func ParseMOTD(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return ""
	}
	var b strings.Builder
	writeComponent(&b, value)
	return b.String()
}

// writeComponent 递归拼装文本组件；extra 在 text 之后按原顺序输出。
func writeComponent(b *strings.Builder, value any) {
	switch v := value.(type) {
	case string:
		b.WriteString(v)
	case []any:
		for _, item := range v {
			writeComponent(b, item)
		}
	case map[string]any:
		style := componentStyle(v)
		if text, ok := v["text"]; ok {
			b.WriteString(style)
			switch t := text.(type) {
			case string:
				b.WriteString(t)
			default:
				writeComponent(b, t)
			}
		}
		if extra, ok := v["extra"]; ok {
			writeComponent(b, extra)
		}
	}
}

// componentStyle 根据组件属性生成 § 样式前缀。
func componentStyle(obj map[string]any) string {
	var b strings.Builder
	if color, ok := obj["color"].(string); ok {
		if code, ok := colorCodes[color]; ok {
			b.WriteString("§")
			b.WriteString(code)
		} else if strings.HasPrefix(color, "#") {
			b.WriteString(color)
		}
	}
	if truthy(obj["bold"]) {
		b.WriteString("§l")
	}
	if truthy(obj["italic"]) {
		b.WriteString("§o")
	}
	if truthy(obj["underline"]) {
		b.WriteString("§n")
	}
	if truthy(obj["strikethrough"]) {
		b.WriteString("§m")
	}
	return b.String()
}

// truthy 接受布尔值或字符串 "true"（忽略大小写）。
func truthy(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		ok, err := strconv.ParseBool(v)
		return err == nil && ok
	default:
		return false
	}
}

// ParseStatus 解析 1.7+ 状态响应 JSON。
func ParseStatus(payload []byte) (Status, error) {
	var raw struct {
		Version *struct {
			Name     string `json:"name"`
			Protocol int    `json:"protocol"`
		} `json:"version"`
		Players *struct {
			Max    int `json:"max"`
			Online int `json:"online"`
			Sample []struct {
				Name string `json:"name"`
			} `json:"sample"`
		} `json:"players"`
		Description json.RawMessage `json:"description"`
		Favicon     string          `json:"favicon"`
		ModInfo     *struct {
			ModList []struct {
				ModID   string `json:"modid"`
				Version string `json:"version"`
			} `json:"modList"`
		} `json:"modinfo"`
	}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return Status{}, fmt.Errorf("%w: %w", ErrBadResponse, err)
	}
	if raw.Version == nil {
		return Status{}, fmt.Errorf("%w: 缺少 version 字段", ErrBadResponse)
	}
	st := Status{
		Version:  raw.Version.Name,
		Protocol: raw.Version.Protocol,
		MOTD:     ParseMOTD(raw.Description),
		Favicon:  raw.Favicon,
	}
	if raw.Players != nil {
		st.PlayersOnline = raw.Players.Online
		st.PlayersMax = raw.Players.Max
		for _, s := range raw.Players.Sample {
			st.PlayerSample = append(st.PlayerSample, s.Name)
		}
	}
	if raw.ModInfo != nil {
		for _, m := range raw.ModInfo.ModList {
			st.Mods = append(st.Mods, ModInfo{ID: m.ModID, Version: m.Version})
		}
	}
	return st, nil
}

// ParseLegacyStatus 解析 1.6 及以下服务器的旧版探测响应。
//
// 响应为 0xFF 开头的踢出包（长度字段 + UTF-16BE 文本），或直接以 UTF-8
// 传入的 §1 分隔文本；字段依次为 §1、协议号、版本、MOTD、在线人数、最大人数。
func ParseLegacyStatus(payload []byte) (Status, error) {
	if len(payload) == 0 {
		return Status{}, fmt.Errorf("%w: 旧版响应为空", ErrBadResponse)
	}
	var text string
	if payload[0] == 0xFF {
		if len(payload) < 3 {
			return Status{}, fmt.Errorf("%w: 旧版响应头不完整", ErrBadResponse)
		}
		body := payload[3:]
		if len(body)%2 == 0 && looksUTF16BE(body) {
			text = decodeUTF16BE(body)
		} else {
			text = string(body)
		}
	} else {
		text = string(payload)
	}

	fields := strings.Split(text, "\x00")
	if len(fields) < 6 {
		return Status{}, fmt.Errorf("%w: 旧版响应字段不足 %d 个", ErrBadResponse, len(fields))
	}
	if !strings.HasPrefix(strings.TrimSpace(fields[0]), "§1") {
		return Status{}, fmt.Errorf("%w: 旧版响应缺少 §1 标识", ErrBadResponse)
	}
	protocol, err := strconv.Atoi(strings.TrimSpace(fields[1]))
	if err != nil {
		return Status{}, fmt.Errorf("%w: 旧版协议号无效: %w", ErrBadResponse, err)
	}
	online, err := strconv.Atoi(strings.TrimSpace(fields[4]))
	if err != nil {
		return Status{}, fmt.Errorf("%w: 旧版在线人数无效: %w", ErrBadResponse, err)
	}
	maxPlayers, err := strconv.Atoi(strings.TrimSpace(fields[5]))
	if err != nil {
		return Status{}, fmt.Errorf("%w: 旧版最大人数无效: %w", ErrBadResponse, err)
	}
	return Status{
		Version:       fields[2],
		MOTD:          fields[3],
		Protocol:      protocol,
		PlayersOnline: online,
		PlayersMax:    maxPlayers,
	}, nil
}

// looksUTF16BE 判断字节流是否呈现 UTF-16BE ASCII 特征（偶数位大量 0 字节）。
func looksUTF16BE(body []byte) bool {
	if len(body) < 2 {
		return false
	}
	zeros := 0
	for i := 0; i < len(body); i += 2 {
		if body[i] == 0 {
			zeros++
		}
	}
	return zeros*2 >= len(body)/2
}

// decodeUTF16BE 把大端 UTF-16 字节流解码为字符串。
func decodeUTF16BE(data []byte) string {
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = binary.BigEndian.Uint16(data[2*i:])
	}
	return string(utf16.Decode(units))
}
