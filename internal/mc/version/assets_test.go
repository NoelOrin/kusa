package version

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestParseAssetIndex(t *testing.T) {
	data := []byte(`{"id":"5","objects":{"minecraft/sounds.ogg":{"hash":"abcdef0123456789","size":123}}}`)
	got, err := ParseAssetIndex(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "5" || got.Objects["minecraft/sounds.ogg"].Size != 123 {
		t.Fatalf("解析结果 = %+v", got)
	}
}

func TestParseAssetIndexRejectsInvalid(t *testing.T) {
	for _, raw := range []string{"{", `{"id":"5"}`, `{"objects":{"a":{"size":1}}}`} {
		if _, err := ParseAssetIndex([]byte(raw)); !errors.Is(err, ErrInvalidManifest) {
			t.Fatalf("索引 %s 应返回 ErrInvalidManifest, got %v", raw, err)
		}
	}
}

func TestResolveAssetsPathsAndURLs(t *testing.T) {
	index, err := ParseAssetIndex([]byte(`{"id":"5","objects":{"minecraft/sounds.ogg":{"hash":"abcdef","size":123}}}`))
	if err != nil {
		t.Fatal(err)
	}
	assets := ResolveAssets(index, "https://resources.download.minecraft.net/", "/game")
	if len(assets) != 1 {
		t.Fatalf("资产数 = %d", len(assets))
	}
	a := assets[0]
	wantPath := filepath.Join("/game", "assets", "objects", "ab", "abcdef")
	if a.Path != wantPath || a.URL != "https://resources.download.minecraft.net/ab/abcdef" || a.Name != "minecraft/sounds.ogg" || a.Hash != "abcdef" || a.Size != 123 {
		t.Fatalf("资产解析 = %+v", a)
	}
}

func TestResolveAssetsLegacyVirtual(t *testing.T) {
	index, err := ParseAssetIndex([]byte(`{"id":"legacy","virtual":true,"objects":{"sounds/a.ogg":{"hash":"1234","size":7}}}`))
	if err != nil {
		t.Fatal(err)
	}
	assets := ResolveAssets(index, "https://resources.download.minecraft.net", "/game")
	if len(assets) != 2 {
		t.Fatalf("legacy 应产出对象映射与虚拟映射，得到 %+v", assets)
	}
	wantVirtual := filepath.Join("/game", "assets", "virtual", "legacy", "sounds", "a.ogg")
	found := false
	for _, a := range assets {
		if a.Path == wantVirtual && a.URL == "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("缺少 legacy 虚拟映射: %+v", assets)
	}
}

func TestResolveAssetsEmpty(t *testing.T) {
	index, err := ParseAssetIndex([]byte(`{"id":"1.20.4","objects":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := ResolveAssets(index, "https://example", "/game"); len(got) != 0 {
		t.Fatalf("空索引应产生空列表: %+v", got)
	}
}

func TestAssetPath(t *testing.T) {
	if got, want := AssetPath("/game", "ab1234"), filepath.Join("/game", "assets", "objects", "ab", "ab1234"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
