package sources

import (
	"reflect"
	"testing"
)

func TestOrderPrefersMirrorsByDefault(t *testing.T) {
	official := "https://piston-data.mojang.com/v1/objects/abc/client.jar"
	mirror := "https://bmclapi2.bangbang93.com/v1/objects/abc/client.jar"

	got := Order([]string{official, mirror, official}, false)
	want := []string{mirror, official}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Order(false) = %v, want %v", got, want)
	}

	got = Order([]string{official, mirror}, true)
	want = []string{official, mirror}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Order(true) = %v, want %v", got, want)
	}
}

func TestOrderIgnoresInvalidURLs(t *testing.T) {
	got := Order([]string{"", "   ", "ftp://example.com/a", "://bad", "https://example.com/a"}, false)
	want := []string{"https://example.com/a"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Order = %v, want %v", got, want)
	}
}

func TestForLibraryGeneratesBMCLAPIAndMirrorZ(t *testing.T) {
	url := "https://libraries.minecraft.net/net/minecraftforge/forge/1.20.4/forge-1.20.4.jar"
	got := For(KindLibrary, url, false)

	wantPrefix := []string{
		"https://bmclapi2.bangbang93.com/maven/net/minecraftforge/forge/1.20.4/forge-1.20.4.jar",
		"https://bmclapi2.bangbang93.com/libraries/net/minecraftforge/forge/1.20.4/forge-1.20.4.jar",
		"https://mirrors.cernet.edu.cn/bmclapi/net/minecraftforge/forge/1.20.4/forge-1.20.4.jar?nth=0",
	}
	for i, prefix := range wantPrefix {
		if i >= len(got) || got[i] != prefix {
			t.Fatalf("got[%d] = %q, want %q (all=%v)", i, gotAt(got, i), prefix, got)
		}
	}
	if contains(got, url) {
		t.Fatal("加载器库不走官方源")
	}
	if !contains(got, "https://mirrors.cernet.edu.cn/bmclapi/net/minecraftforge/forge/1.20.4/forge-1.20.4.jar?nth=9") {
		t.Fatal("应包含 MirrorZ nth=9 候选")
	}

	plain := "https://libraries.minecraft.net/com/mojang/patchy/1.1/patchy-1.1.jar"
	plainGot := For(KindLibrary, plain, false)
	if plainGot[len(plainGot)-1] != plain {
		t.Fatalf("普通库末候选应是官方源，got %q", plainGot[len(plainGot)-1])
	}
}

func TestForAssetsAndManifest(t *testing.T) {
	asset := "https://resources.download.minecraft.net/ab/abcdef"
	got := For(KindAssets, asset, false)
	if got[0] != "https://bmclapi2.bangbang93.com/assets/ab/abcdef" {
		t.Fatalf("assets 第一候选 = %q", got[0])
	}
	if got[len(got)-1] != asset {
		t.Fatalf("assets 末候选 = %q", got[len(got)-1])
	}

	manifest := "http://resources.download.minecraft.net/ab/abcdef"
	if got := For(KindManifest, manifest, true); got[0] != "https://resources.download.minecraft.net/ab/abcdef" {
		t.Fatalf("manifest 应升级为 https，got %q", got[0])
	}

	client := "https://piston-data.mojang.com/v1/objects/abc/client.jar"
	if got := For(KindClientJar, client, false); got[0] != "https://bmclapi2.bangbang93.com/v1/objects/abc/client.jar" {
		t.Fatalf("client 镜像 = %q", got[0])
	}
}

func TestForPrefersMojang(t *testing.T) {
	url := "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"
	got := For(KindManifest, url, true)
	if got[0] != url {
		t.Fatalf("PreferMojang 时官方源应第一，got %q", got[0])
	}
	if !contains(got, "https://bmclapi2.bangbang93.com/mc/game/version_manifest_v2.json") {
		t.Fatal("应仍包含 BMCLAPI 备用源")
	}
}

func TestMirrorZURL(t *testing.T) {
	url := "https://bmclapi2.bangbang93.com/maven/com/example/a.jar"
	got, ok := MirrorZURL(url, 3)
	if !ok || got != "https://mirrors.cernet.edu.cn/bmclapi/com/example/a.jar?nth=3" {
		t.Fatalf("MirrorZURL = %q, %v", got, ok)
	}
	if _, ok := MirrorZURL(url, MirrorZMaxAttempts); ok {
		t.Fatal("越界 nth 应返回 false")
	}
	if _, ok := MirrorZURL("https://example.com/a", 0); ok {
		t.Fatal("非 BMCLAPI 地址不应生成 MirrorZ URL")
	}
}

func TestForUpgradesHTTPOfficialURL(t *testing.T) {
	got := For(KindManifest, "http://piston-meta.mojang.com/mc/game/version_manifest_v2.json", true)
	if got[0] != "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json" {
		t.Fatalf("http 官方源应升级为 https，got %q", got[0])
	}
}

func TestForUnknownHostReturnsOriginal(t *testing.T) {
	url := "http://127.0.0.1:8080/file.bin"
	got := For(KindAuto, url, false)
	if !reflect.DeepEqual(got, []string{url}) {
		t.Fatalf("For(KindAuto) = %v", got)
	}
}

func gotAt(ss []string, i int) string {
	if i < 0 || i >= len(ss) {
		return "<missing>"
	}
	return ss[i]
}

func contains(ss []string, target string) bool {
	for _, s := range ss {
		if s == target {
			return true
		}
	}
	return false
}
