package ui

import (
	"sort"
	"strings"
)

// 实例分组视图：收藏、自定义分组、可加模组 / 普通实例自动分组与隐藏分组。
type instanceGroup struct {
	Key          string // favorites、custom:<name>、auto:modable、auto:regular、hidden
	Kind         string // favorites、custom、auto、hidden
	Title        string
	CategoryName string // 仅自定义分类非空
	Items        []InstanceView
}

type instanceGroupLabels struct {
	Favorites string
	Modable   string
	Regular   string
	Hidden    string
}

type instanceGroupOptions struct {
	Search     string
	SortBy     string // default / name / count
	SortDesc   bool
	HideEmpty  bool
	ShowHidden bool
}

// buildInstanceGroups 把实例组织成分组视图：
//
// - ShowHidden 模式只返回非空隐藏分组（同样支持搜索过滤）；
// - 普通模式下隐藏实例不可见；收藏实例进入收藏夹（不重复出现在其他组）；
// - 其余实例先按自定义分类聚合，未指定分类的再按 可安装 Mod / 常规 自动分组；
// - 搜索时隐藏空自定义分类；排序只作用于非收藏分组，收藏夹始终置顶。
func buildInstanceGroups(insts []InstanceView, categories []string, opts instanceGroupOptions, labels instanceGroupLabels) []instanceGroup {
	q := strings.ToLower(strings.TrimSpace(opts.Search))
	matches := func(inst InstanceView) bool {
		if q == "" {
			return true
		}
		for _, s := range []string{inst.Name, inst.GameVersion, inst.VersionID, inst.CustomInfo} {
			if strings.Contains(strings.ToLower(s), q) {
				return true
			}
		}
		return false
	}

	if opts.ShowHidden {
		items := make([]InstanceView, 0)
		for _, inst := range insts {
			if inst.Hidden && matches(inst) {
				items = append(items, inst)
			}
		}
		if len(items) == 0 {
			return nil
		}
		return []instanceGroup{{Key: "hidden", Kind: "hidden", Title: labels.Hidden, Items: items}}
	}

	var favItems []InstanceView
	byCat := map[string][]InstanceView{}
	catOrder := make([]string, 0, len(categories))
	inOrder := map[string]bool{}
	for _, name := range categories {
		if name != "" && !inOrder[name] {
			inOrder[name] = true
			catOrder = append(catOrder, name)
		}
	}
	var modable, regular []InstanceView
	for _, inst := range insts {
		if inst.Hidden || !matches(inst) {
			continue
		}
		switch {
		case inst.Favorite:
			favItems = append(favItems, inst)
		case inst.Group != "":
			byCat[inst.Group] = append(byCat[inst.Group], inst)
			if !inOrder[inst.Group] {
				inOrder[inst.Group] = true
				catOrder = append(catOrder, inst.Group)
			}
		case inst.ModKind == "modded" || inst.ModKind == "optifine" || inst.ModCount > 0:
			modable = append(modable, inst)
		default:
			regular = append(regular, inst)
		}
	}

	groups := make([]instanceGroup, 0, len(catOrder)+3)
	for _, name := range catOrder {
		items := byCat[name]
		if len(items) == 0 && (opts.HideEmpty || q != "") {
			continue
		}
		groups = append(groups, instanceGroup{
			Key: "custom:" + name, Kind: "custom", Title: name, CategoryName: name, Items: items,
		})
	}
	if len(modable) > 0 {
		groups = append(groups, instanceGroup{Key: "auto:modable", Kind: "auto", Title: labels.Modable, Items: modable})
	}
	if len(regular) > 0 {
		groups = append(groups, instanceGroup{Key: "auto:regular", Kind: "auto", Title: labels.Regular, Items: regular})
	}

	sort.SliceStable(groups, func(i, j int) bool {
		switch opts.SortBy {
		case "name":
			return strings.ToLower(groups[i].Title) < strings.ToLower(groups[j].Title)
		case "count":
			if len(groups[i].Items) != len(groups[j].Items) {
				return len(groups[i].Items) < len(groups[j].Items)
			}
			return strings.ToLower(groups[i].Title) < strings.ToLower(groups[j].Title)
		}
		return false
	})
	if opts.SortDesc {
		for l, r := 0, len(groups)-1; l < r; l, r = l+1, r-1 {
			groups[l], groups[r] = groups[r], groups[l]
		}
	}
	if len(favItems) > 0 {
		groups = append([]instanceGroup{{Key: "favorites", Kind: "favorites", Title: labels.Favorites, Items: favItems}}, groups...)
	}
	return groups
}
