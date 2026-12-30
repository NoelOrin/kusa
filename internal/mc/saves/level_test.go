package saves

import (
	"errors"
	"reflect"
	"testing"

	"github.com/NoelOrin/kusa/internal/nbt"
)

func TestParseLevelDataCompound(t *testing.T) {
	root := map[string]any{
		"Data": map[string]any{
			"LevelName":   "Test World",
			"DataVersion": int32(3700),
			"Version": map[string]any{
				"Name": "1.20.4",
				"Id":   int32(3700),
			},
			"GameMode":   int32(1),
			"Difficulty": int32(2),
			"Time":       int64(999),
			"DayTime":    int64(6000),
			"Seed":       int64(-12345),
			"LastPlayed": int64(1700000000000),
			"Hardcore":   int8(1),
			"Icon": map[string]any{
				"id": []byte{0x89, 0x50, 0x4e, 0x47},
			},
		},
	}

	got, err := ParseLevel(root)
	if err != nil {
		t.Fatal(err)
	}
	want := LevelData{
		Name:        "Test World",
		DataVersion: 3700,
		VersionName: "1.20.4",
		VersionID:   "3700",
		GameMode:    GameModeCreative,
		Difficulty:  DifficultyNormal,
		Time:        999,
		DayTime:     6000,
		Seed:        -12345,
		LastPlayed:  1700000000000,
		Hardcore:    true,
		Icon:        []byte{0x89, 0x50, 0x4e, 0x47},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseLevel = %+v, want %+v", got, want)
	}
}

func TestParseLevelOptionalFieldsDefault(t *testing.T) {
	got, err := ParseLevel(map[string]any{"Data": map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "" || got.GameMode != GameModeSurvival || got.Time != 0 || got.Hardcore {
		t.Fatalf("可选字段应取零值: %+v", got)
	}
}

func TestParseLevelWrongTypeReturnsErrCorruptNBT(t *testing.T) {
	cases := map[string]map[string]any{
		"missing Data":  {"Foo": map[string]any{}},
		"Data not map":  {"Data": int32(5)},
		"Name type":     {"Data": map[string]any{"LevelName": int32(7)}},
		"GameMode type": {"Data": map[string]any{"GameMode": "creative"}},
		"Time type":     {"Data": map[string]any{"Time": int32(10)}},
		"Version type":  {"Data": map[string]any{"Version": "1.20"}},
		"Icon type":     {"Data": map[string]any{"Icon": []byte{1, 2}}},
	}
	for name, root := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseLevel(root); !errors.Is(err, ErrCorruptNBT) {
				t.Fatalf("err = %v, want ErrCorruptNBT", err)
			}
		})
	}
}

func TestParseLevelVersionIDFromInt(t *testing.T) {
	got, err := ParseLevel(map[string]any{
		"Data": map[string]any{"Version": map[string]any{"Id": int32(3465)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.VersionID != "3465" {
		t.Fatalf("VersionID = %q, want 3465", got.VersionID)
	}
}

func makeLevelFile(t *testing.T, dir, name string) {
	t.Helper()
	root := map[string]any{
		"Data": map[string]any{
			"LevelName":   name,
			"DataVersion": int32(3700),
			"Version":     map[string]any{"Name": "1.20.4"},
			"GameMode":    int32(0),
			"Difficulty":  int32(1),
			"Time":        int64(100),
		},
	}
	if err := nbt.WriteGzip(dir+"/level.dat", root); err != nil {
		t.Fatal(err)
	}
}
