package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTheme(t *testing.T, dir, filename, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, filename), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadMissingDirIsEmpty(t *testing.T) {
	got, err := Loader{Dir: filepath.Join(t.TempDir(), "nope")}.Load()
	if err != nil {
		t.Fatalf("目录不存在不应报错: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("应为空，得到 %+v", got)
	}
}

func TestLoadReadsValidTheme(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "mine.json", `{"name":"mine","base":"warm","mode":"dark","brand":"#0559ff"}`)

	got, err := Loader{Dir: dir}.Load()
	if err != nil {
		t.Fatal(err)
	}
	th, ok := got["mine"]
	if !ok {
		t.Fatalf("未加载到主题: %+v", got)
	}
	if th.Base != BaseWarm || th.Mode != ModeDark || th.Brand != "#0559ff" {
		t.Fatalf("字段解析错误: %+v", th)
	}
}

func TestLoadSkipsNonJSONFiles(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "readme.txt", "not a theme")
	writeTheme(t, dir, "ok.json", `{"name":"ok"}`)

	got, err := Loader{Dir: dir}.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("应只加载 json，得到 %+v", got)
	}
}

func TestLoadKeepsGoodThemesWhenOneIsBroken(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "good.json", `{"name":"good"}`)
	writeTheme(t, dir, "bad.json", "{ not json")

	got, err := Loader{Dir: dir}.Load()
	if err == nil {
		t.Fatal("有坏文件时应返回错误")
	}
	if _, ok := got["good"]; !ok {
		t.Fatal("好主题不应因坏文件而丢失")
	}
	if !strings.Contains(err.Error(), "bad.json") {
		t.Fatalf("错误应指出坏文件: %v", err)
	}
}

func TestLoadRejectsDuplicateName(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "a.json", `{"name":"same"}`)
	writeTheme(t, dir, "b.json", `{"name":"same"}`)

	_, err := Loader{Dir: dir}.Load()
	if err == nil || !strings.Contains(err.Error(), "重复") {
		t.Fatalf("重名应报错，得到 %v", err)
	}
}

func TestReadFileRejectsUnknownField(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.json")
	// basee 是 base 的拼写错误，必须报错而不是静默忽略。
	if err := os.WriteFile(path, []byte(`{"name":"x","basee":"warm"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := ReadFile(path); err == nil {
		t.Fatal("未知字段应报错")
	}
}

func TestReadFileRejectsInvalidTheme(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.json")
	if err := os.WriteFile(path, []byte(`{"name":"x","brand":"nope"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFile(path); err == nil {
		t.Fatal("非法品牌色应报错")
	}
}

func TestReadFileReportsMissing(t *testing.T) {
	if _, err := ReadFile(filepath.Join(t.TempDir(), "nope.json")); err == nil {
		t.Fatal("文件不存在应报错")
	}
}

func TestSaveThenLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	original := Theme{
		Name:       "roundtrip",
		Base:       BaseWarm,
		Mode:       ModeLight,
		Brand:      "#112233",
		Overrides:  map[string]string{"BgContainer": "#ffffff"},
		Appearance: Appearance{Background: "bg.png", Opacity: 0.85, Vibrancy: VibrancyGlass, Blur: 12},
	}

	path, err := Save(dir, original)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "roundtrip.json" {
		t.Fatalf("文件名 = %q", filepath.Base(path))
	}

	loaded, err := ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Brand != original.Brand {
		t.Fatalf("Brand = %q", loaded.Brand)
	}
	if loaded.Appearance.Opacity != 0.85 || loaded.Appearance.Blur != 12 {
		t.Fatalf("外观字段丢失: %+v", loaded.Appearance)
	}
	if loaded.Appearance.Vibrancy != VibrancyGlass {
		t.Fatalf("vibrancy = %q", loaded.Appearance.Vibrancy)
	}
}

func TestSaveRejectsInvalidTheme(t *testing.T) {
	if _, err := Save(t.TempDir(), Theme{}); err == nil {
		t.Fatal("缺 name 应报错")
	}
}

func TestSaveLeavesNoTempFile(t *testing.T) {
	dir := t.TempDir()
	if _, err := Save(dir, Default()); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("残留临时文件: %s", e.Name())
		}
	}
}

func TestSaveRejectsUnsafeThemeName(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"../evil", "a/b", `a\b`, "..", ".", " bad", "bad ", "a:b", "a?b", "a\nb"} {
		spec := Default()
		spec.Name = name
		if _, err := Save(dir, spec); err == nil {
			t.Fatalf("主题名 %q 应被拒绝", name)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("非法主题名不应写出文件: %v", entries)
	}
}

func TestRemoveDeletesOnlyMatchingTheme(t *testing.T) {
	dir := t.TempDir()
	// 文件名与主题名不同，验证按文件内 name 删除。
	writeTheme(t, dir, "handwritten.json", `{"name":"mine"}`)
	if _, err := Save(dir, Default()); err != nil {
		t.Fatal(err)
	}

	removed, err := Remove(dir, "mine")
	if err != nil || !removed {
		t.Fatalf("Remove = %v, %v", removed, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "handwritten.json")); !os.IsNotExist(err) {
		t.Fatalf("主题文件应被删除: %v", err)
	}
	if _, err := ReadFile(filepath.Join(dir, "default.json")); err != nil {
		t.Fatalf("其他主题不应受影响: %v", err)
	}

	removed, err = Remove(dir, "mine")
	if err != nil || removed {
		t.Fatalf("重复删除 = %v, %v", removed, err)
	}
	removed, err = Remove(filepath.Join(dir, "missing"), "mine")
	if err != nil || removed {
		t.Fatalf("目录不存在 = %v, %v", removed, err)
	}
}
