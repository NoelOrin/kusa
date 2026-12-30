package loader

import (
	"strings"
	"testing"
	"unicode"
)

func TestLabelSevenKinds(t *testing.T) {
	cases := []struct {
		name  string
		kind  Kind
		entry Entry
		key   string
		args  map[string]string
	}{
		{
			name:  "Fabric 稳定版",
			kind:  Fabric,
			entry: Entry{ReleaseType: "stable"},
			key:   "Download.Version.Type.Stable",
		},
		{
			name:  "Forge 推荐版",
			kind:  Forge,
			entry: Entry{ReleaseType: "stable", ReleaseTime: "2024-01-02T00:00:00Z", Recommended: true, Category: "installer"},
			key:   "loader.forge.entry",
			args: map[string]string{
				"category":    "installer",
				"releaseTime": "2024-01-02T00:00:00Z",
				"recommended": "true",
			},
		},
		{
			name:  "NeoForge 预览版",
			kind:  NeoForge,
			entry: Entry{ReleaseType: "beta"},
			key:   "Download.Version.Type.Preview",
		},
		{
			name:  "OptiFine 兼容 NeoForge",
			kind:  OptiFine,
			entry: Entry{ReleaseType: "stable", ReleaseTime: "2024-01-02", RequiredNeoForgeVersion: "119"},
			key:   "loader.optifine.entry",
			args: map[string]string{
				"type":        "Download.Version.Type.Stable",
				"releaseTime": "2024-01-02",
				"forge":       "",
				"neoforge":    "119",
				"compat":      "neoforge",
			},
		},
		{
			name:  "OptiFine 不兼容",
			kind:  OptiFine,
			entry: Entry{ReleaseType: "beta"},
			key:   "loader.optifine.entry",
			args: map[string]string{
				"type":        "Download.Version.Type.Preview",
				"releaseTime": "",
				"forge":       "",
				"neoforge":    "",
				"compat":      "incompatible",
			},
		},
		{
			name:  "LiteLoader 预览版",
			kind:  LiteLoader,
			entry: Entry{ReleaseType: "beta", ReleaseTime: "2024-01-02T00:00:00Z"},
			key:   "loader.liteloader.entry",
			args: map[string]string{
				"type":        "Download.Version.Type.Preview",
				"releaseTime": "2024-01-02T00:00:00Z",
			},
		},
		{
			name:  "LabyMod 快照",
			kind:  LabyMod,
			entry: Entry{ReleaseType: "snapshot"},
			key:   "Download.Version.Type.Snapshot",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Label(c.kind, c.entry)
			if got.Key != c.key {
				t.Fatalf("Key = %q, want %q", got.Key, c.key)
			}
			if len(got.Args) != len(c.args) {
				t.Fatalf("Args = %v, want %v", got.Args, c.args)
			}
			for k, want := range c.args {
				if got.Args[k] != want {
					t.Fatalf("Args[%q] = %q, want %q", k, got.Args[k], want)
				}
			}
			for _, text := range append([]string{got.Key}, mapValues(got.Args)...) {
				for _, r := range text {
					if unicode.Is(unicode.Han, r) {
						t.Fatalf("标签不应含硬编码中文: %q", text)
					}
				}
			}
			if got.Key == "" || strings.TrimSpace(got.Key) != got.Key {
				t.Fatalf("Key 非法: %q", got.Key)
			}
		})
	}
}

func mapValues(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}
