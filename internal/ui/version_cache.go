package ui

import (
	"sort"
	"time"

	"github.com/lobehub/lobe-mygo/pkg/field"

	"github.com/NoelOrin/kusa/internal/mc/version"
)

// versionListKey 标识一份 Minecraft 版本清单；清单被替换（通常是异步加载完成）时 key 变化，缓存失效。
// 除切片首元素地址与长度外还记录首尾版本 id，避免旧切片释放后新切片恰好复用到同一地址且长度相同时误命中。
type versionListKey struct {
	first *VersionOptionView
	n     int
	head  string
	tail  string
}

// versionListCache 缓存 MinecraftVersions 的排序结果与派生视图，避免每帧重建和重排整份版本清单。
type versionListCache struct {
	key        versionListKey
	sorted     []VersionOptionView
	byCategory map[version.Category][]VersionOptionView
	loaderGame map[string][]VersionOptionView
	options    []field.SelectOption
}

func (s *State) versionListKey() versionListKey {
	if len(s.MinecraftVersions) == 0 {
		return versionListKey{}
	}
	n := len(s.MinecraftVersions)
	return versionListKey{first: &s.MinecraftVersions[0], n: n, head: s.MinecraftVersions[0].ID, tail: s.MinecraftVersions[n-1].ID}
}

// versionsView 返回与当前 MinecraftVersions 对应的缓存视图，必要时重建。
func (s *State) versionsView() *versionListCache {
	key := s.versionListKey()
	c := &s.versionCache
	if c.key == key && (key.n == 0 || c.sorted != nil) {
		return c
	}
	*c = versionListCache{key: key, loaderGame: map[string][]VersionOptionView{}}
	if key.n == 0 {
		return c
	}
	// 发布时间只解析一次，排序比较器里不再反复 time.Parse。
	times := make([]time.Time, key.n)
	for i, v := range s.MinecraftVersions {
		times[i] = versionTime(v.ReleaseTime)
	}
	order := make([]int, key.n)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return times[order[i]].After(times[order[j]]) })
	c.sorted = make([]VersionOptionView, key.n)
	for i, idx := range order {
		c.sorted[i] = s.MinecraftVersions[idx]
	}
	c.byCategory = make(map[version.Category][]VersionOptionView)
	for _, v := range c.sorted {
		category := version.Classify(version.Summary{ID: v.ID, Type: v.Type, ReleaseTime: v.ReleaseTime})
		c.byCategory[category] = append(c.byCategory[category], v)
	}
	c.options = make([]field.SelectOption, 0, key.n)
	for _, v := range s.MinecraftVersions {
		label := v.ID
		if v.Type != "" {
			label += " · " + v.Type
		}
		c.options = append(c.options, field.SelectOption{Value: v.ID, Label: label})
	}
	return c
}

// installVersionsByCategory 按发布时间倒序给版本分组；结果按版本清单缓存。
func (s *State) installVersionsByCategory() map[version.Category][]VersionOptionView {
	return s.versionsView().byCategory
}

// versionSelectOptions 返回游戏版本下拉选项；标签拼接结果按版本清单缓存。
func (s *State) versionSelectOptions() []field.SelectOption {
	return s.versionsView().options
}

// loaderGameVersions 返回适配指定加载器的游戏版本（发布时间倒序）；过滤结果按加载器缓存。
func (s *State) loaderGameVersions(loaderID string) []VersionOptionView {
	c := s.versionsView()
	if gameVersions, ok := c.loaderGame[loaderID]; ok {
		return gameVersions
	}
	var gameVersions []VersionOptionView
	for _, v := range c.sorted {
		if loaderApplicable(loaderID, v.ID) {
			gameVersions = append(gameVersions, v)
		}
	}
	c.loaderGame[loaderID] = gameVersions
	return gameVersions
}
