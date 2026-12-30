package comp

import (
	"errors"
	"testing"
)

func TestParseLink(t *testing.T) {
	cases := []struct {
		raw  string
		want LinkRef
	}{
		{
			"https://modrinth.com/mod/sodium",
			LinkRef{Source: Modrinth, ProjectType: Mod, Slug: "sodium"},
		},
		{
			"https://modrinth.com/mod/sodium/version/abc123",
			LinkRef{Source: Modrinth, ProjectType: Mod, Slug: "sodium", FileID: "abc123"},
		},
		{
			"https://modrinth.com/modpack/fabulously-optimized",
			LinkRef{Source: Modrinth, ProjectType: Modpack, Slug: "fabulously-optimized"},
		},
		{
			"https://modrinth.com/shader/complementary-reimagined",
			LinkRef{Source: Modrinth, ProjectType: Shader, Slug: "complementary-reimagined"},
		},
		{
			"https://modrinth.com/datapack/veinmining",
			LinkRef{Source: Modrinth, ProjectType: DataPack, Slug: "veinmining"},
		},
		{
			"https://www.curseforge.com/minecraft/mc-mods/jei",
			LinkRef{Source: CurseForge, ProjectType: Mod, Slug: "jei"},
		},
		{
			"https://www.curseforge.com/minecraft/mc-mods/jei/files/4593543",
			LinkRef{Source: CurseForge, ProjectType: Mod, Slug: "jei", FileID: "4593543"},
		},
		{
			"https://www.curseforge.com/minecraft/texture-packs/fresh-animations",
			LinkRef{Source: CurseForge, ProjectType: ResourcePack, Slug: "fresh-animations"},
		},
		{
			"https://www.curseforge.com/minecraft/data-packs/vanilla-tweaks",
			LinkRef{Source: CurseForge, ProjectType: DataPack, Slug: "vanilla-tweaks"},
		},
		{
			"https://www.curseforge.com/minecraft/worlds/terralith",
			LinkRef{Source: CurseForge, ProjectType: World, Slug: "terralith"},
		},
		{
			"https://www.curseforge.com/projects/238222",
			LinkRef{Source: CurseForge, ProjectType: Mod, ProjectID: "238222"},
		},
		{
			"https://modrinth.com/project/AANobbMI",
			LinkRef{Source: Modrinth, ProjectType: Mod, ProjectID: "AANobbMI"},
		},
	}
	for _, tc := range cases {
		c := &Client{api: NewAPIClient(0)}
		got, err := c.ParseLink(tc.raw)
		if err != nil {
			t.Errorf("ParseLink(%q) 出错: %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseLink(%q) = %+v，期望 %+v", tc.raw, got, tc.want)
		}
	}
}

func TestParseLinkInvalid(t *testing.T) {
	bad := []string{
		"",
		"not a url",
		"https://example.com/mod/foo",
		"https://modrinth.com/",
		"https://www.curseforge.com/minecraft/mc-mods/jei/files/not-a-number",
		"ftp://modrinth.com/mod/foo",
	}
	for _, raw := range bad {
		c := &Client{api: NewAPIClient(0)}
		if _, err := c.ParseLink(raw); !errors.Is(err, ErrNotFound) {
			t.Errorf("ParseLink(%q) 错误 = %v，期望 ErrNotFound", raw, err)
		}
	}
}
