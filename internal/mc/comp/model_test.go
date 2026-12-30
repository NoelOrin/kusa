package comp

import (
	"errors"
	"testing"
)

func TestSourceValid(t *testing.T) {
	cases := []struct {
		src  Source
		want bool
	}{
		{Modrinth, true},
		{CurseForge, true},
		{Source("unknown"), false},
		{Source(""), false},
	}
	for _, tc := range cases {
		if got := tc.src.Valid(); got != tc.want {
			t.Errorf("Source(%q).Valid() = %v，期望 %v", tc.src, got, tc.want)
		}
	}
}

func TestProjectTypeValid(t *testing.T) {
	for _, pt := range []ProjectType{Mod, Modpack, ResourcePack, Shader, DataPack, World} {
		if !pt.Valid() {
			t.Errorf("ProjectType(%q).Valid() = false，期望 true", pt)
		}
	}
	if ProjectType("other").Valid() {
		t.Error("未知 ProjectType 应无效")
	}
}

func TestFileValidate(t *testing.T) {
	valid := File{
		ID:          "v1",
		Name:        "sodium.jar",
		Version:     "1.0",
		URL:         "https://example.com/sodium.jar",
		Size:        1024,
		ReleaseType: Release,
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("合法 File.Validate() 出错: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*File)
	}{
		{"空 URL", func(f *File) { f.URL = "" }},
		{"非法 URL", func(f *File) { f.URL = "ftp://example.com/a" }},
		{"负大小", func(f *File) { f.Size = -1 }},
		{"路径穿越文件名", func(f *File) { f.Name = "../evil.jar" }},
		{"未知发布类型", func(f *File) { f.ReleaseType = ReleaseType(9) }},
	}
	for _, tc := range cases {
		f := valid
		tc.mutate(&f)
		err := f.Validate()
		if err == nil {
			t.Errorf("%s: 期望校验失败", tc.name)
			continue
		}
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: 错误 %v 未包装 ErrInvalid", tc.name, err)
		}
	}
}

func TestFilterFiles(t *testing.T) {
	files := []File{
		{ID: "release-fabric", GameVersions: []string{"1.20.1"}, Loaders: []string{"fabric"}, ReleaseType: Release},
		{ID: "beta-fabric", GameVersions: []string{"1.20.1"}, Loaders: []string{"fabric"}, ReleaseType: Beta},
		{ID: "release-forge", GameVersions: []string{"1.20.1"}, Loaders: []string{"forge"}, ReleaseType: Release},
		{ID: "release-119", GameVersions: []string{"1.19.2"}, Loaders: []string{"fabric"}, ReleaseType: Release},
	}
	got := FilterFiles(files, FileFilter{GameVersion: "1.20.1", Loader: "fabric", ReleaseType: Release})
	if len(got) != 1 || got[0].ID != "release-fabric" {
		t.Fatalf("FilterFiles() = %+v，期望仅 release-fabric", got)
	}
	if got := FilterFiles(files, FileFilter{GameVersion: "1.20.1", Loader: "FABRIC"}); len(got) != 2 {
		t.Fatalf("FilterFiles() 大小写不敏感 loader 应有 2 条，实际 %d", len(got))
	}
	if got := FilterFiles(files, FileFilter{}); len(got) != 4 {
		t.Fatalf("空过滤应返回全部 4 条，实际 %d", len(got))
	}
}
