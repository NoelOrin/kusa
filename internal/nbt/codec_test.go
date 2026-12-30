package nbt

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func sampleRoot() map[string]any {
	return map[string]any{
		"Data": map[string]any{
			"LevelName":   "My World",
			"DataVersion": int32(3700),
			"GameMode":    int32(1),
			"Difficulty":  int32(2),
			"Time":        int64(123456789),
			"Seed":        int64(-42),
			"Hardcore":    int8(1),
			"Version": map[string]any{
				"Name": "1.20.4",
				"Id":   int32(3700),
			},
			"Icon": map[string]any{
				"id": []byte{0x89, 0x50, 0x4e, 0x47},
			},
			"TestList":    []any{int32(1), int32(2), int32(3)},
			"TestIntArr":  []int32{7, 8},
			"TestLongArr": []int64{9, 10},
			"TestShort":   int16(300),
			"TestFloat":   float32(1.5),
			"TestDouble":  float64(2.25),
			"EmptyList":   []any{},
		},
	}
}

func TestNBTGzipRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "level.dat")
	want := sampleRoot()
	if err := WriteGzip(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadGzip(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NBT 往返结果不一致:\ngot  = %#v\nwant = %#v", got, want)
	}
}

func TestNBTDecodeEncodeBytes(t *testing.T) {
	var buf bytes.Buffer
	root := map[string]any{
		"a": []byte{1, 2, 3},
		"b": "中文",
		"c": []any{map[string]any{"k": int64(8)}},
	}
	if err := Encode(&buf, root); err != nil {
		t.Fatal(err)
	}
	got, err := Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, root) {
		t.Fatalf("got = %#v, want = %#v", got, root)
	}
}

func TestNBTTruncatedGzip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "level.dat")
	if err := WriteGzip(path, sampleRoot()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data[:len(data)/2], 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadGzip(path); !errors.Is(err, ErrInvalidNBT) {
		t.Fatalf("截断的 gzip 应返回 ErrInvalidNBT，得到 %v", err)
	}
}

func TestNBTInvalidPayload(t *testing.T) {
	cases := map[string][]byte{
		"empty":       {},
		"wrong root":  {1, 0, 0, 0},
		"bad tag":     {10, 0, 0, 99, 0, 0},
		"short name":  {10, 0, 10, 'a'},
		"huge array":  {10, 0, 0, 7, 0, 1, 'a', 0x7f, 0xff, 0xff, 0xff},
		"missing end": {10, 0, 0, 3, 0, 1, 'a', 0, 0, 0, 1},
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(bytes.NewReader(data)); !errors.Is(err, ErrInvalidNBT) {
				t.Fatalf("非法 NBT 应返回 ErrInvalidNBT，得到 %v", err)
			}
		})
	}
}

func TestNBTEncodeRejectsMixedList(t *testing.T) {
	err := Encode(&bytes.Buffer{}, map[string]any{"bad": []any{int32(1), "str"}})
	if !errors.Is(err, ErrInvalidNBT) {
		t.Fatalf("混合类型列表应返回 ErrInvalidNBT，得到 %v", err)
	}
}
