package install

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/mc/version"
	dl "github.com/NoelOrin/kusa/internal/net"
)

func TestBuildIncludesAssetsFromIndex(t *testing.T) {
	m := version.Manifest{
		ID:         "1.20.4",
		AssetIndex: &version.AssetIndex{ID: "5", URL: "https://piston-meta.mojang.com/v1/packages/abc/5.json", SHA1: "222"},
	}
	index := version.AssetIndexData{
		ID: "5",
		Objects: map[string]version.AssetObject{
			"minecraft/sounds.json": {Hash: "abcdef1234", Size: 42},
		},
	}
	layout := Layout{Root: "/game", VersionID: "1.20.4"}
	plan, err := BuildWithOptions(m, layout, version.Environment{OS: "darwin", Arch: "arm64"}, BuildOptions{AssetIndex: index})
	if err != nil {
		t.Fatal(err)
	}
	wantDest := filepath.Join("/game", "assets", "objects", "ab", "abcdef1234")
	found := false
	for _, task := range plan.Tasks {
		if task.Dest == wantDest {
			found = true
			if task.SHA1 != "abcdef1234" || task.Size != 42 {
				t.Fatalf("资源任务校验信息错误: %+v", task)
			}
			if len(task.Sources) == 0 || task.Sources[0] != "https://bmclapi2.bangbang93.com/assets/ab/abcdef1234" {
				t.Fatalf("资源候选源顺序错误: %+v", task.Sources)
			}
		}
	}
	if !found {
		t.Fatalf("资源对象未纳入计划: %+v", plan.Tasks)
	}
}

func TestBuildIncludesVirtualLegacyAssets(t *testing.T) {
	m := version.Manifest{
		ID:         "1.12.2",
		AssetIndex: &version.AssetIndex{ID: "legacy", URL: "https://piston-meta.mojang.com/v1/packages/abc/legacy.json"},
	}
	index := version.AssetIndexData{
		ID:      "legacy",
		Virtual: true,
		Objects: map[string]version.AssetObject{
			"minecraft/lang/en_US.lang": {Hash: "aabbcc", Size: 7},
		},
	}
	layout := Layout{Root: "/game", VersionID: "1.12.2"}
	plan, err := BuildWithOptions(m, layout, version.Environment{OS: "darwin"}, BuildOptions{AssetIndex: index})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.VirtualAssets) != 1 {
		t.Fatalf("虚拟映射资源 = %+v", plan.VirtualAssets)
	}
	want := filepath.Join("/game", "assets", "virtual", "legacy", "minecraft", "lang", "en_US.lang")
	if plan.VirtualAssets[0].Path != want || plan.VirtualAssets[0].URL != "" {
		t.Fatalf("虚拟映射资源错误: %+v", plan.VirtualAssets[0])
	}
}

func TestBuildNativeOSKeysAliases(t *testing.T) {
	for _, key := range []string{"osx", "macos", "darwin"} {
		m := version.Manifest{
			ID: "1.20.4",
			Libraries: []version.Library{{
				Name:    "org.lwjgl:lwjgl:3.3.1",
				Natives: map[string]string{key: "natives-" + key + "-${arch}"},
				Downloads: &version.LibraryDownloads{
					Classifiers: map[string]*version.Artifact{
						"natives-" + key + "-arm64": {URL: "https://example/n.jar"},
					},
				},
			}},
		}
		plan, err := Build(m, Layout{Root: "/game", VersionID: "1.20.4"}, version.Environment{OS: "darwin", Arch: "arm64"})
		if err != nil {
			t.Fatalf("%s 别名解析失败: %v", key, err)
		}
		found := false
		for _, task := range plan.Tasks {
			if strings.Contains(task.Dest, "natives-"+key+"-arm64") {
				found = true
			}
		}
		if len(plan.Natives) != 1 || !found {
			t.Fatalf("%s 别名未命中: %+v", key, plan)
		}
	}
}

func TestBuildGeneratesSourcesForAndMirrors(t *testing.T) {
	m := version.Manifest{
		ID: "1.20.4",
		Downloads: version.Downloads{
			Client: &version.Artifact{URL: "https://launcher.mojang.com/v1/objects/abc/client.jar", SHA1: "s"},
		},
	}
	layout := Layout{Root: "/game", VersionID: "1.20.4"}
	plan, err := BuildWithOptions(m, layout, version.Environment{OS: "darwin"}, BuildOptions{
		Mirrors: []string{"https://mirror.example.com/mc/"},
	})
	if err != nil {
		t.Fatal(err)
	}
	sources := plan.Tasks[0].Sources
	if len(sources) < 3 || sources[0] != "https://mirror.example.com/mc/v1/objects/abc/client.jar" {
		t.Fatalf("镜像源应优先且包含自定义镜像: %+v", sources)
	}
	if !strings.Contains(strings.Join(sources, ","), "bmclapi2.bangbang93.com") ||
		!strings.Contains(strings.Join(sources, ","), "launcher.mojang.com") {
		t.Fatalf("候选源应含 BMCLAPI 与官方源: %+v", sources)
	}

	preferred, err := BuildWithOptions(m, layout, version.Environment{OS: "darwin"}, BuildOptions{PreferMojang: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := preferred.Tasks[0].Sources[0]; got != "https://launcher.mojang.com/v1/objects/abc/client.jar" {
		t.Fatalf("PreferMojang 时首个候选应为官方源: %q", got)
	}
}

func TestBuildAppliesNativeOverrides(t *testing.T) {
	m := version.Manifest{
		ID: "1.20.4",
		Libraries: []version.Library{{
			Name:    "org.lwjgl:lwjgl:3.3.1",
			Natives: map[string]string{"osx": "natives-macos-${arch}"},
			Downloads: &version.LibraryDownloads{
				Classifiers: map[string]*version.Artifact{
					"natives-macos-arm64": {URL: "https://example/old.jar", SHA1: "old"},
				},
			},
		}},
	}
	ov := version.NativeOverrides{Replacements: map[string]version.NativeOverrideEntry{
		"org.lwjgl:lwjgl:3.3.1:natives-macos-arm64": {
			Name: "org.lwjgl:lwjgl:3.3.3:natives-macos-arm64",
			SHA1: "new",
			Size: 99,
		},
	}}
	plan, err := BuildWithOptions(m, Layout{Root: "/game", VersionID: "1.20.4"},
		version.Environment{OS: "darwin", Arch: "arm64"}, BuildOptions{Overrides: ov})
	if err != nil {
		t.Fatal(err)
	}
	var replaced *dl.Task
	for i := range plan.Tasks {
		if strings.Contains(plan.Tasks[i].Dest, "3.3.3") {
			replaced = &plan.Tasks[i]
		}
	}
	if replaced == nil || replaced.SHA1 != "new" || replaced.Size != 99 {
		t.Fatalf("native override 未生效: %+v", plan.Tasks)
	}
}

func TestBuildLibraryCustomURLKeepsArtifactChecksum(t *testing.T) {
	m := version.Manifest{
		ID: "1.20.4",
		Libraries: []version.Library{{
			Name:      "com.example:lib:1.0",
			URL:       "https://repo.example.com/maven",
			Downloads: &version.LibraryDownloads{Artifact: &version.Artifact{URL: "https://libraries.minecraft.net/com/example/lib/1.0/lib-1.0.jar", SHA1: "aaa", Size: 12}},
		}},
	}
	plan, err := Build(m, Layout{Root: "/game", VersionID: "1.20.4"}, version.Environment{OS: "darwin"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Tasks) != 1 || plan.Tasks[0].URL != "https://repo.example.com/maven/com/example/lib/1.0/lib-1.0.jar" ||
		plan.Tasks[0].SHA1 != "aaa" || plan.Tasks[0].Size != 12 {
		t.Fatalf("自定义库 URL 优先级或校验信息错误: %+v", plan.Tasks)
	}
}

func TestBuildSkipsLocalLibraries(t *testing.T) {
	m := version.Manifest{
		ID: "1.20.4",
		Libraries: []version.Library{{
			Name:      "net.minecraft:local:1.0",
			Hint:      "local",
			Downloads: &version.LibraryDownloads{Artifact: &version.Artifact{URL: "https://example/local.jar"}},
		}},
	}
	plan, err := Build(m, Layout{Root: "/game", VersionID: "1.20.4"}, version.Environment{OS: "darwin"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Tasks) != 0 {
		t.Fatalf("local 库不应下载: %+v", plan.Tasks)
	}
}

func TestMavenToPath(t *testing.T) {
	got, err := MavenToPath("org.ow2.asm:asm:9.6")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join("org", "ow2", "asm", "asm", "9.6", "asm-9.6.jar")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestMavenToPathWithClassifier(t *testing.T) {
	got, err := MavenToPath("org.lwjgl:lwjgl:3.3.1:natives-macos-arm64")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(got, "lwjgl-3.3.1-natives-macos-arm64.jar") {
		t.Fatalf("got %q", got)
	}
}

func TestMavenToPathRejectsShort(t *testing.T) {
	if _, err := MavenToPath("group:artifact"); err == nil {
		t.Fatal("坐标不完整应报错")
	}
}

func TestBuildPlansClientJar(t *testing.T) {
	m := version.Manifest{
		ID: "1.20.4",
		Downloads: version.Downloads{
			Client: &version.Artifact{URL: "https://example/client.jar", SHA1: "abc", Size: 10},
		},
	}
	layout := Layout{Root: "/game", VersionID: "1.20.4"}

	plan, err := Build(m, layout, version.Environment{OS: "darwin", Arch: "arm64"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Tasks) != 1 {
		t.Fatalf("任务数 = %d, want 1", len(plan.Tasks))
	}
	if plan.Tasks[0].Dest != layout.JarPath() {
		t.Fatalf("Dest = %q, want %q", plan.Tasks[0].Dest, layout.JarPath())
	}
}

func TestBuildSkipsLibrariesFailingRules(t *testing.T) {
	m := version.Manifest{
		ID: "1.20.4",
		Libraries: []version.Library{
			{
				Name:      "windows-only:lib:1.0",
				Downloads: &version.LibraryDownloads{Artifact: &version.Artifact{URL: "https://example/w.jar"}},
				Rules:     []version.Rule{{Action: "allow", OS: &version.OSRule{Name: "windows"}}},
			},
		},
	}

	plan, err := Build(m, Layout{Root: "/game", VersionID: "1.20.4"}, version.Environment{OS: "darwin", Arch: "arm64"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Tasks) != 0 {
		t.Fatalf("windows 专属库不该出现在 darwin 计划里: %+v", plan.Tasks)
	}
}

func TestBuildIncludesMatchingLibrary(t *testing.T) {
	m := version.Manifest{
		ID: "1.20.4",
		Libraries: []version.Library{
			{
				Name:      "com.example:lib:2.0",
				Downloads: &version.LibraryDownloads{Artifact: &version.Artifact{URL: "https://example/lib.jar", SHA1: "def"}},
			},
		},
	}

	plan, err := Build(m, Layout{Root: "/game", VersionID: "1.20.4"}, version.Environment{OS: "darwin", Arch: "arm64"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Tasks) != 1 {
		t.Fatalf("任务数 = %d, want 1", len(plan.Tasks))
	}
	want := filepath.Join("/game", "libraries", "com", "example", "lib", "2.0", "lib-2.0.jar")
	if plan.Tasks[0].Dest != want {
		t.Fatalf("Dest = %q, want %q", plan.Tasks[0].Dest, want)
	}
}

func TestBuildPlansNativeForPlatform(t *testing.T) {
	m := version.Manifest{
		ID: "1.20.4",
		Libraries: []version.Library{
			{
				Name:    "org.lwjgl:lwjgl:3.3.1",
				Natives: map[string]string{"darwin": "natives-macos-${arch}"},
				Downloads: &version.LibraryDownloads{
					Classifiers: map[string]*version.Artifact{
						"natives-macos-arm64": {URL: "https://example/native.jar", SHA1: "111"},
					},
				},
			},
		},
	}

	plan, err := Build(m, Layout{Root: "/game", VersionID: "1.20.4"}, version.Environment{OS: "darwin", Arch: "arm64"})
	if err != nil {
		t.Fatal(err)
	}
	var nativeTask *dl.Task
	for i := range plan.Tasks {
		if strings.Contains(plan.Tasks[i].Dest, "natives-macos-arm64") {
			nativeTask = &plan.Tasks[i]
		}
	}
	if nativeTask == nil {
		t.Fatalf("native 任务缺失: %+v", plan.Tasks)
	}
	if nativeTask.SHA1 != "111" {
		t.Fatalf("native 校验信息错误: %+v", nativeTask)
	}
	if len(plan.Natives) != 1 {
		t.Fatalf("Natives = %+v", plan.Natives)
	}
}

func TestBuildPlansAssetIndex(t *testing.T) {
	m := version.Manifest{
		ID:         "1.20.4",
		AssetIndex: &version.AssetIndex{ID: "5", URL: "https://example/index.json", SHA1: "222"},
	}

	plan, err := Build(m, Layout{Root: "/game", VersionID: "1.20.4"}, version.Environment{OS: "darwin"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Tasks) != 1 || !strings.Contains(plan.Tasks[0].Dest, filepath.Join("assets", "indexes", "5.json")) {
		t.Fatalf("资源索引规划错误: %+v", plan.Tasks)
	}
}

func TestBuildRequiresID(t *testing.T) {
	if _, err := Build(version.Manifest{}, Layout{Root: "/g", VersionID: "x"}, version.Environment{}); err == nil {
		t.Fatal("缺 id 应报错")
	}
}

func TestCurrentEnvironmentMapsArch(t *testing.T) {
	env := CurrentEnvironment()
	if env.OS == "" || env.Arch == "" {
		t.Fatalf("环境不完整: %+v", env)
	}
	if env.Arch == "amd64" || env.Arch == "386" {
		t.Fatalf("arch 未映射成清单用语: %q", env.Arch)
	}
}
