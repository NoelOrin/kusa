package version

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeOSKeys(t *testing.T) {
	mac, err := NativeOSKeys("darwin")
	if err != nil {
		t.Fatal(err)
	}
	wantMac := []string{"osx", "macos", "darwin"}
	if strings.Join(mac, ",") != strings.Join(wantMac, ",") {
		t.Fatalf("darwin 别名 = %v, want %v", mac, wantMac)
	}

	win, err := NativeOSKeys("windows")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(win, ",") != "windows" {
		t.Fatalf("windows 别名 = %v", win)
	}

	if _, err := NativeOSKeys("linux"); !errors.Is(err, ErrUnsupportedOS) {
		t.Fatalf("linux 应返回 ErrUnsupportedOS, got %v", err)
	}
}

func TestResolveLibrariesFiltersRules(t *testing.T) {
	m := Manifest{Libraries: []Library{
		{
			Name:      "windows:only:1.0",
			Downloads: &LibraryDownloads{Artifact: &Artifact{URL: "https://example/w.jar"}},
			Rules:     []Rule{{Action: "allow", OS: &OSRule{Name: "windows"}}},
		},
		{
			Name:      "mac:only:1.0",
			Downloads: &LibraryDownloads{Artifact: &Artifact{URL: "https://example/m.jar"}},
			Rules:     []Rule{{Action: "allow", OS: &OSRule{Name: "osx"}}},
		},
	}}
	libs, err := ResolveLibraries(m, Environment{OS: "darwin", Arch: "arm64"}, "/game", NativeOverrides{})
	if err != nil {
		t.Fatal(err)
	}
	if len(libs) != 1 || libs[0].Name != "mac:only:1.0" {
		t.Fatalf("规则过滤结果 = %+v", libs)
	}
}

func TestResolveLibrariesArtifactAndCustomURL(t *testing.T) {
	m := Manifest{Libraries: []Library{
		{
			Name: "com.example:artifact:1.0",
			Downloads: &LibraryDownloads{Artifact: &Artifact{
				URL:  "https://libraries.minecraft.net/com/example/artifact/1.0/artifact-1.0.jar",
				SHA1: "abc",
				Size: 42,
			}},
		},
		{
			Name: "com.example:custom:2.0",
			URL:  "https://repo.example.com/maven/",
			Downloads: &LibraryDownloads{Artifact: &Artifact{
				URL:  "https://libraries.minecraft.net/com/example/custom/2.0/custom-2.0.jar",
				SHA1: "def",
			}},
		},
		{Name: "com.example:fallback:3.0"},
	}}
	libs, err := ResolveLibraries(m, Environment{OS: "darwin", Arch: "arm64"}, "/game", NativeOverrides{})
	if err != nil {
		t.Fatal(err)
	}
	if len(libs) != 3 {
		t.Fatalf("库数 = %d, want 3", len(libs))
	}
	if libs[0].URL != "https://libraries.minecraft.net/com/example/artifact/1.0/artifact-1.0.jar" || libs[0].SHA1 != "abc" || libs[0].Size != 42 {
		t.Fatalf("artifact 信息 = %+v", libs[0])
	}
	if want := "https://repo.example.com/maven/com/example/custom/2.0/custom-2.0.jar"; libs[1].URL != want {
		t.Fatalf("自定义库根地址 URL = %q, want %q", libs[1].URL, want)
	}
	if libs[1].SHA1 != "def" {
		t.Fatalf("自定义库应保留 artifact 的 sha1: %+v", libs[1])
	}
	if want := "https://libraries.minecraft.net/com/example/fallback/3.0/fallback-3.0.jar"; libs[2].URL != want {
		t.Fatalf("Maven 回退 URL = %q, want %q", libs[2].URL, want)
	}
	wantPath := filepath.Join("/game", "libraries", "com", "example", "fallback", "3.0", "fallback-3.0.jar")
	if libs[2].Path != wantPath {
		t.Fatalf("Path = %q, want %q", libs[2].Path, wantPath)
	}
}

func TestResolveLibrariesUsesArtifactPath(t *testing.T) {
	m := Manifest{Libraries: []Library{{
		Name: "org.lwjgl:lwjgl:3.3.3",
		Downloads: &LibraryDownloads{Artifact: &Artifact{
			Path: "org/lwjgl/lwjgl/3.3.3/lwjgl-3.3.3-custom.jar",
			URL:  "https://example/lwjgl.jar",
		}},
	}}}
	libs, err := ResolveLibraries(m, Environment{OS: "darwin", Arch: "arm64"}, "/game", NativeOverrides{})
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join("/game", "libraries", "org", "lwjgl", "lwjgl", "3.3.3", "lwjgl-3.3.3-custom.jar")
	if libs[0].Path != want {
		t.Fatalf("Path = %q, want %q", libs[0].Path, want)
	}
}

func TestResolveLibrariesMacOSOsxNative(t *testing.T) {
	m := Manifest{Libraries: []Library{
		{
			Name:    "org.lwjgl:lwjgl:3.3.3",
			Natives: map[string]string{"osx": "natives-macos-${arch}", "windows": "natives-windows"},
			Extract: &Extract{Exclude: []string{"META-INF/"}},
			Downloads: &LibraryDownloads{
				Artifact: &Artifact{URL: "https://example/lwjgl.jar"},
				Classifiers: map[string]*Artifact{
					"natives-macos-arm64": {URL: "https://example/lwjgl-macos-arm64.jar", SHA1: "111", Size: 99},
				},
			},
		},
	}}
	libs, err := ResolveLibraries(m, Environment{OS: "darwin", Arch: "arm64"}, "/game", NativeOverrides{})
	if err != nil {
		t.Fatal(err)
	}
	if len(libs) != 2 {
		t.Fatalf("应有主 jar 与 native jar，得到 %+v", libs)
	}
	n := libs[1]
	if !n.Native || n.Classifier != "natives-macos-arm64" || n.URL != "https://example/lwjgl-macos-arm64.jar" || n.SHA1 != "111" || n.Size != 99 {
		t.Fatalf("native 解析错误: %+v", n)
	}
	if n.Name != "org.lwjgl:lwjgl:3.3.3:natives-macos-arm64" {
		t.Fatalf("native Name = %q", n.Name)
	}
	if !strings.HasSuffix(n.Path, filepath.Join("lwjgl-3.3.3-natives-macos-arm64.jar")) {
		t.Fatalf("native Path = %q", n.Path)
	}
	if len(n.Exclude) != 1 || n.Exclude[0] != "META-INF/" {
		t.Fatalf("Exclude = %v", n.Exclude)
	}
}

func TestResolveLibrariesOrderedNativeAlias(t *testing.T) {
	// osx 优先于 macos，两者都存在时只取 osx。
	m := Manifest{Libraries: []Library{{
		Name:    "org.lwjgl:lwjgl:3.3.3",
		Natives: map[string]string{"osx": "natives-macos", "macos": "natives-osx"},
		Downloads: &LibraryDownloads{Classifiers: map[string]*Artifact{
			"natives-macos": {URL: "https://example/osx.jar"},
			"natives-osx":   {URL: "https://example/macos.jar"},
		}},
	}}}
	libs, err := ResolveLibraries(m, Environment{OS: "darwin", Arch: "x64"}, "/game", NativeOverrides{})
	if err != nil {
		t.Fatal(err)
	}
	if len(libs) != 2 || libs[1].Classifier != "natives-macos" {
		t.Fatalf("有序别名应命中 osx: %+v", libs)
	}
}

func TestResolveLibrariesDarwinAliasCompatibility(t *testing.T) {
	// 兼容清单中直接写 darwin 的旧用例。
	m := Manifest{Libraries: []Library{{
		Name:    "org.lwjgl:lwjgl:3.3.1",
		Natives: map[string]string{"darwin": "natives-macos-${arch}"},
		Downloads: &LibraryDownloads{Classifiers: map[string]*Artifact{
			"natives-macos-arm64": {URL: "https://example/native.jar"},
		}},
	}}}
	libs, err := ResolveLibraries(m, Environment{OS: "darwin", Arch: "arm64"}, "/game", NativeOverrides{})
	if err != nil {
		t.Fatal(err)
	}
	if len(libs) != 2 || !libs[1].Native {
		t.Fatalf("darwin 键应通过有序别名命中: %+v", libs)
	}
}

func TestResolveLibrariesDedupByName(t *testing.T) {
	m := Manifest{Libraries: []Library{
		{Name: "a:b:1", Downloads: &LibraryDownloads{Artifact: &Artifact{URL: "https://example/1.jar", SHA1: "first"}}},
		{Name: "a:b:1", Downloads: &LibraryDownloads{Artifact: &Artifact{URL: "https://example/2.jar", SHA1: "second"}}},
	}}
	libs, err := ResolveLibraries(m, Environment{OS: "windows", Arch: "x64"}, "/game", NativeOverrides{})
	if err != nil {
		t.Fatal(err)
	}
	if len(libs) != 1 || libs[0].SHA1 != "first" {
		t.Fatalf("去重应保序保留首次出现: %+v", libs)
	}
}

func TestResolveLibrariesRejectsUnsupportedOS(t *testing.T) {
	_, err := ResolveLibraries(Manifest{}, Environment{OS: "linux", Arch: "x64"}, "/game", NativeOverrides{})
	if !errors.Is(err, ErrUnsupportedOS) {
		t.Fatalf("应返回 ErrUnsupportedOS, got %v", err)
	}
}

func TestLoadNativeOverrides(t *testing.T) {
	data := []byte(`{"replacements":{"org.lwjgl:lwjgl-freetype:3.4.3:natives-macos-arm64":{"name":"org.lwjgl:lwjgl-freetype:3.4.3-mojang-2.15.0:natives-macos-arm64","sha1":"95ef","size":1125234}}}`)
	ov, err := LoadNativeOverrides(data)
	if err != nil {
		t.Fatal(err)
	}
	entry := ov.Replacements["org.lwjgl:lwjgl-freetype:3.4.3:natives-macos-arm64"]
	if entry.Name != "org.lwjgl:lwjgl-freetype:3.4.3-mojang-2.15.0:natives-macos-arm64" || entry.Size != 1125234 {
		t.Fatalf("覆盖表解析错误: %+v", entry)
	}
	if _, err := LoadNativeOverrides([]byte("{")); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("非法覆盖表应返回 ErrInvalidManifest, got %v", err)
	}
}

func TestApplyOverridesRewritesAndRemovesConflicts(t *testing.T) {
	ov, err := LoadNativeOverrides([]byte(`{"replacements":{
		"org.lwjgl:lwjgl-freetype:3.4.3:natives-macos-arm64":{"name":"org.lwjgl:lwjgl-freetype:3.4.3-mojang-2.15.0:natives-macos-arm64","sha1":"new","size":100}
	}}`))
	if err != nil {
		t.Fatal(err)
	}
	libs := []ResolvedLibrary{
		{Name: "org.lwjgl:lwjgl-freetype:3.4.3-mojang-2.15.0:natives-macos-arm64", Path: filepath.Join("/game", "libraries", "org", "lwjgl", "lwjgl-freetype", "3.4.3-mojang-2.15.0", "lwjgl-freetype-3.4.3-mojang-2.15.0-natives-macos-arm64.jar"), SHA1: "already", Native: true},
		{Name: "org.lwjgl:lwjgl-freetype:3.4.3:natives-macos-arm64", Path: filepath.Join("/game", "libraries", "org", "lwjgl", "lwjgl-freetype", "3.4.3", "lwjgl-freetype-3.4.3-natives-macos-arm64.jar"), SHA1: "old", Native: true},
		{Name: "com.example:keep:1.0"},
	}
	got, n := ApplyOverrides(libs, ov)
	if n != 0 {
		t.Fatalf("已有替换目标时应移除脆弱条目，改写数 = %d", n)
	}
	if len(got) != 2 || got[0].SHA1 != "already" || got[1].Name != "com.example:keep:1.0" {
		t.Fatalf("冲突移除结果 = %+v", got)
	}

	got, n = ApplyOverrides([]ResolvedLibrary{
		{Name: "org.lwjgl:lwjgl-freetype:3.4.3:natives-macos-arm64", Path: filepath.Join("/game", "libraries", "org", "lwjgl", "lwjgl-freetype", "3.4.3", "lwjgl-freetype-3.4.3-natives-macos-arm64.jar"), SHA1: "old", Native: true},
	}, ov)
	if n != 1 || len(got) != 1 {
		t.Fatalf("改写结果 = %+v, n=%d", got, n)
	}
	wantPath := filepath.Join("/game", "libraries", "org", "lwjgl", "lwjgl-freetype", "3.4.3-mojang-2.15.0", "lwjgl-freetype-3.4.3-mojang-2.15.0-natives-macos-arm64.jar")
	if got[0].Path != wantPath || got[0].SHA1 != "new" || got[0].Size != 100 {
		t.Fatalf("覆盖字段错误: %+v", got[0])
	}
	if got[0].URL != "https://libraries.minecraft.net/org/lwjgl/lwjgl-freetype/3.4.3-mojang-2.15.0/lwjgl-freetype-3.4.3-mojang-2.15.0-natives-macos-arm64.jar" {
		t.Fatalf("覆盖 URL 错误: %q", got[0].URL)
	}
}

func TestClasspathOrder(t *testing.T) {
	m := Manifest{Libraries: []Library{
		{
			Name:    "org.lwjgl:lwjgl:3.3.3",
			Natives: map[string]string{"osx": "natives-macos-${arch}"},
			Downloads: &LibraryDownloads{
				Artifact:    &Artifact{URL: "https://example/lwjgl.jar"},
				Classifiers: map[string]*Artifact{"natives-macos-arm64": {URL: "https://example/native.jar"}},
			},
		},
		{Name: "com.example:second:1.0", Downloads: &LibraryDownloads{Artifact: &Artifact{URL: "https://example/second.jar"}}},
	}}
	cp, err := Classpath(m, Environment{OS: "darwin", Arch: "arm64"}, "/game", NativeOverrides{}, "/game/versions/1.20.4/1.20.4.jar")
	if err != nil {
		t.Fatal(err)
	}
	if len(cp) != 3 {
		t.Fatalf("classpath 应含 client jar + 两个非 native 库，得到 %v", cp)
	}
	if cp[0] != "/game/versions/1.20.4/1.20.4.jar" {
		t.Fatalf("首项应为客户端 jar: %v", cp)
	}
	if !strings.HasSuffix(cp[1], "lwjgl-3.3.3.jar") || !strings.HasSuffix(cp[2], "second-1.0.jar") {
		t.Fatalf("classpath 顺序错误: %v", cp)
	}
	for _, p := range cp {
		if strings.Contains(p, "natives") {
			t.Fatalf("classpath 不应含 native: %v", cp)
		}
	}
}
