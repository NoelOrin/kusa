package link

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestParseMOTD(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "empty", raw: "", want: ""},
		{name: "null", raw: "null", want: ""},
		{name: "plain string", raw: `"Hello"`, want: "Hello"},
		{name: "object text", raw: `{"text":"Hello"}`, want: "Hello"},
		{name: "object extra", raw: `{"text":"Hello ","extra":[{"text":"World"}]}`, want: "Hello World"},
		{name: "style", raw: `{"text":"Hi","color":"red","bold":true}`, want: "§c§lHi"},
		{name: "nested style", raw: `{"text":"A","extra":[{"text":"B","color":"#ff00ff","italic":true,"underline":true,"strikethrough":true}]}`, want: "A#ff00ff§o§n§mB"},
		{name: "array", raw: `["A",{"text":"B"}]`, want: "AB"},
		{name: "string bool", raw: `{"text":"X","bold":"true"}`, want: "§lX"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ParseMOTD(json.RawMessage(tc.raw)); got != tc.want {
				t.Fatalf("ParseMOTD(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestParseStatus(t *testing.T) {
	payload := []byte(`{
		"version": {"name": "1.20.1", "protocol": 763},
		"players": {"max": 20, "online": 3, "sample": [{"name":"Alice","id":"1"},{"name":"Bob","id":"2"}]},
		"description": {"text": "Hello ", "extra": [{"text": "World", "color": "red", "bold": true}]},
		"favicon": "data:image/png;base64,AAA",
		"modinfo": {"type": "FML", "modList": [{"modid":"forge","version":"47.2.0"}]}
	}`)
	st, err := ParseStatus(payload)
	if err != nil {
		t.Fatalf("ParseStatus error: %v", err)
	}
	if st.Version != "1.20.1" || st.Protocol != 763 {
		t.Fatalf("version = %+v", st)
	}
	if st.MOTD != "Hello §c§lWorld" {
		t.Fatalf("MOTD = %q", st.MOTD)
	}
	if st.PlayersOnline != 3 || st.PlayersMax != 20 {
		t.Fatalf("players = %d/%d", st.PlayersOnline, st.PlayersMax)
	}
	if len(st.PlayerSample) != 2 || st.PlayerSample[0] != "Alice" || st.PlayerSample[1] != "Bob" {
		t.Fatalf("sample = %v", st.PlayerSample)
	}
	if st.Favicon != "data:image/png;base64,AAA" {
		t.Fatalf("favicon = %q", st.Favicon)
	}
	if len(st.Mods) != 1 || st.Mods[0].ID != "forge" || st.Mods[0].Version != "47.2.0" {
		t.Fatalf("mods = %+v", st.Mods)
	}
}

func TestParseStatusInvalid(t *testing.T) {
	for _, payload := range []string{"not json", `{"players":{}}`, `[]`} {
		if _, err := ParseStatus([]byte(payload)); !errors.Is(err, ErrBadResponse) {
			t.Fatalf("ParseStatus(%q) err = %v, want ErrBadResponse", payload, err)
		}
	}
}

func legacyPayload(version string, protocol int, motd string, online, max int) []byte {
	text := "§1\x00" + itoa(protocol) + "\x00" + version + "\x00" + motd + "\x00" + itoa(online) + "\x00" + itoa(max)
	units := utf16.Encode([]rune(text))
	body := make([]byte, len(units)*2)
	for i, u := range units {
		binary.BigEndian.PutUint16(body[i*2:], u)
	}
	out := make([]byte, 3+len(body))
	out[0] = 0xFF
	binary.BigEndian.PutUint16(out[1:], uint16(len(body)))
	copy(out[3:], body)
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func TestParseLegacyStatus(t *testing.T) {
	payload := legacyPayload("1.5.2", 61, "Old Server", 7, 20)
	st, err := ParseLegacyStatus(payload)
	if err != nil {
		t.Fatalf("ParseLegacyStatus error: %v", err)
	}
	if st.Version != "1.5.2" || st.Protocol != 61 || st.MOTD != "Old Server" || st.PlayersOnline != 7 || st.PlayersMax != 20 {
		t.Fatalf("unexpected status: %+v", st)
	}
	// 直接以 UTF-8 文本传入同样可解析。
	raw := "§1\x00127\x001.20.1\x00Raw\x002\x0010"
	st2, err := ParseLegacyStatus([]byte(raw))
	if err != nil {
		t.Fatalf("ParseLegacyStatus raw error: %v", err)
	}
	if st2.Version != "1.20.1" || st2.MOTD != "Raw" || st2.PlayersOnline != 2 || st2.PlayersMax != 10 {
		t.Fatalf("unexpected raw status: %+v", st2)
	}
}

func TestParseLegacyStatusInvalid(t *testing.T) {
	cases := [][]byte{
		nil,
		{0xFF},
		{0xFF, 0x00, 0x05, 'a'},
		[]byte("garbage"),
		[]byte("§1\x00abc\x00v\x00m\x001\x001"),
	}
	for _, payload := range cases {
		if _, err := ParseLegacyStatus(payload); !errors.Is(err, ErrBadResponse) {
			t.Fatalf("ParseLegacyStatus(%v) err = %v, want ErrBadResponse", payload, err)
		}
	}
}

func TestFrames(t *testing.T) {
	frame := EncodeFrame([]byte("hello"))
	if len(frame) != 9 || frame[0] != 0 || frame[1] != 0 || frame[2] != 0 || frame[3] != 5 {
		t.Fatalf("unexpected frame: %v", frame)
	}
	payload, err := DecodeFrame(frame)
	if err != nil || string(payload) != "hello" {
		t.Fatalf("DecodeFrame = %q, %v", payload, err)
	}
	empty := EncodeFrame(nil)
	if got, err := DecodeFrame(empty); err != nil || len(got) != 0 {
		t.Fatalf("empty frame decode = %v, %v", got, err)
	}
	for _, bad := range [][]byte{
		{0, 0, 0},
		{0, 0, 0, 5, 'a'},
		{0, 0, 0, 2, 'a', 'b', 'c'},
		{0xFF, 0xFF, 0xFF, 0xFF},
	} {
		if _, err := DecodeFrame(bad); !errors.Is(err, ErrBadResponse) && !errors.Is(err, ErrTimeout) {
			if err == nil || !strings.Contains(err.Error(), "帧") {
				t.Fatalf("DecodeFrame(%v) err = %v, want frame error", bad, err)
			}
		}
	}
}
