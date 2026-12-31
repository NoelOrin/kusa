package ui

import "testing"

var testGroupLabels = instanceGroupLabels{Favorites: "Favorites", Modable: "Modded", Regular: "General", Hidden: "Hidden"}

func TestBuildInstanceGroupsFavoritesAndCustomAndAuto(t *testing.T) {
	insts := []InstanceView{
		{Name: "fav", Group: "RPG", Favorite: true, ModKind: "vanilla"},
		{Name: "inRPG", Group: "RPG", ModKind: "vanilla"},
		{Name: "modded1", ModKind: "modded"},
		{Name: "plain", ModKind: "vanilla"},
		{Name: "hiddenMod", Hidden: true, ModKind: "modded"},
	}
	groups := buildInstanceGroups(insts, []string{"RPG", "空分类"}, instanceGroupOptions{}, testGroupLabels)
	if len(groups) != 5 {
		t.Fatalf("应为 收藏夹/RPG/空分类/Modded/General 共 5 组，得到 %+v", groups)
	}
	if groups[0].Kind != "favorites" || len(groups[0].Items) != 1 || groups[0].Items[0].Name != "fav" {
		t.Fatalf("首组应为收藏夹: %+v", groups[0])
	}
	if groups[1].Title != "RPG" || len(groups[1].Items) != 1 || groups[1].Items[0].Name != "inRPG" {
		t.Fatalf("收藏实例不应重复出现在自定义分类: %+v", groups[1])
	}
	if groups[2].CategoryName != "空分类" || len(groups[2].Items) != 0 {
		t.Fatalf("第三组应为可见的空自定义分类: %+v", groups[2])
	}
	if groups[3].Key != "auto:modable" || len(groups[3].Items) != 1 || groups[3].Items[0].Name != "modded1" {
		t.Fatalf("第四组应为可安装 Mod: %+v", groups[3])
	}
	if groups[4].Key != "auto:regular" || len(groups[4].Items) != 1 || groups[4].Items[0].Name != "plain" {
		t.Fatalf("第五组应为常规分组且排除隐藏实例: %+v", groups[4])
	}
}

func TestBuildInstanceGroupsSearchAndEmptyVisibility(t *testing.T) {
	insts := []InstanceView{{Name: "Alpha", Group: "RPG", CustomInfo: "生存", GameVersion: "1.20.4"}}
	// 搜索时即使 HideEmpty=false 也不显示空自定义分类
	groups := buildInstanceGroups(insts, []string{"RPG", "空分类"}, instanceGroupOptions{Search: "生存", HideEmpty: false}, testGroupLabels)
	if len(groups) != 1 || groups[0].Title != "RPG" {
		t.Fatalf("搜索应只命中自定义分类 RPG 且不产生空分组: %+v", groups)
	}
	// 不搜索且 HideEmpty=true 时空分类隐藏
	groups = buildInstanceGroups(insts, []string{"RPG", "空分类"}, instanceGroupOptions{HideEmpty: true}, testGroupLabels)
	if len(groups) != 1 || len(groups[0].Items) != 1 || groups[0].Title != "RPG" {
		t.Fatalf("隐藏空分组后应只剩 RPG（含 1 项）: %+v", groups)
	}
	// 按版本号大小写不敏感搜索无结果时返回空
	groups = buildInstanceGroups(insts, []string{"RPG"}, instanceGroupOptions{Search: "1.21"}, testGroupLabels)
	if len(groups) != 0 {
		t.Fatalf("无匹配搜索应返回空分组列表: %+v", groups)
	}
}

func TestBuildInstanceGroupsHiddenMode(t *testing.T) {
	insts := []InstanceView{{Name: "a", Hidden: true}, {Name: "b", Hidden: false}}
	groups := buildInstanceGroups(insts, nil, instanceGroupOptions{ShowHidden: true}, testGroupLabels)
	if len(groups) != 1 || groups[0].Kind != "hidden" || len(groups[0].Items) != 1 || groups[0].Items[0].Name != "a" {
		t.Fatalf("隐藏模式应只返回非空隐藏分组: %+v", groups)
	}
	if got := buildInstanceGroups(insts, nil, instanceGroupOptions{ShowHidden: true, Search: "b"}, testGroupLabels); len(got) != 0 {
		t.Fatalf("隐藏模式搜索无匹配应返回空: %+v", got)
	}
}

func TestBuildInstanceGroupsSortKeepsFavoritesOnTop(t *testing.T) {
	insts := []InstanceView{
		{Name: "f1", Favorite: true},
		{Name: "a1", Group: "B"}, {Name: "a2", Group: "B"},
		{Name: "b1", Group: "A"},
	}
	groups := buildInstanceGroups(insts, []string{"B", "A"}, instanceGroupOptions{SortBy: "name", SortDesc: true}, testGroupLabels)
	// 非收藏组为 B(2), A(1)：名称升序为 A,B，降序翻转为 B,A；收藏夹始终最前
	if len(groups) != 3 || groups[0].Kind != "favorites" || groups[1].Title != "B" || groups[2].Title != "A" {
		t.Fatalf("名称降序且收藏置顶不符: %+v", groups)
	}
	groups = buildInstanceGroups(insts, []string{"B", "A"}, instanceGroupOptions{SortBy: "count"}, testGroupLabels)
	if len(groups) != 3 || groups[0].Kind != "favorites" || groups[1].Title != "A" || groups[2].Title != "B" {
		t.Fatalf("按数量升序且收藏置顶不符: %+v", groups)
	}
}
