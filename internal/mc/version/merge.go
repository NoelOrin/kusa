package version

import "fmt"

// Merge 把 child 合并到 parent 之上，返回完整清单。
//
// 合并顺序遵循 Mojang 约定：
//   - child 的非空标量字段覆盖 parent；
//   - Libraries 前拼 child 的库（child 优先命中，避免被原版覆盖）；
//   - Arguments 的 game/jvm 前拼 child 的项；
//   - 旧格式 minecraftArguments 只有 child 没给新格式时才生效。
func Merge(parent, child Manifest) Manifest {
	out := parent

	if child.ID != "" {
		out.ID = child.ID
	}
	if child.GameVersion != "" {
		out.GameVersion = child.GameVersion
	}
	// inheritsFrom 属于 child 自身的指向，合并后不再需要。
	out.InheritsFrom = ""
	if child.Type != "" {
		out.Type = child.Type
	}
	if child.MainClass != "" {
		out.MainClass = child.MainClass
	}
	if child.Assets != "" {
		out.Assets = child.Assets
	}
	if child.AssetIndex != nil {
		out.AssetIndex = child.AssetIndex
	}
	if child.JavaVersion != nil {
		out.JavaVersion = child.JavaVersion
	}

	if len(child.Libraries) > 0 {
		libs := make([]Library, 0, len(child.Libraries)+len(parent.Libraries))
		libs = append(libs, child.Libraries...)
		libs = append(libs, parent.Libraries...)
		out.Libraries = libs
	}

	if child.Arguments != nil {
		out.Arguments = mergeArguments(parent.Arguments, child.Arguments)
		// 新格式与旧格式互斥：用了 arguments 就丢掉 minecraftArguments。
		out.LegacyArguments = ""
	} else if child.LegacyArguments != "" {
		out.LegacyArguments = child.LegacyArguments
	}

	out.Downloads = mergeDownloads(parent.Downloads, child.Downloads)
	return out
}

func mergeArguments(parent, child *Arguments) *Arguments {
	if parent == nil {
		return child
	}
	if child == nil {
		return parent
	}
	game := make([]Argument, 0, len(child.Game)+len(parent.Game))
	game = append(game, child.Game...)
	game = append(game, parent.Game...)

	jvm := make([]Argument, 0, len(child.JVM)+len(parent.JVM))
	jvm = append(jvm, child.JVM...)
	jvm = append(jvm, parent.JVM...)

	return &Arguments{Game: game, JVM: jvm}
}

func mergeDownloads(parent, child Downloads) Downloads {
	out := parent
	if child.Client != nil {
		out.Client = child.Client
	}
	if child.Server != nil {
		out.Server = child.Server
	}
	if child.ClientMappings != nil {
		out.ClientMappings = child.ClientMappings
	}
	return out
}

// Resolve 沿继承链把 head 与其所有祖先合并成完整清单。
//
// lookup 按版本 id 取清单；找不到时返回错误而不是空清单——
// 缺祖先会让 classpath 不完整，启动必然失败，必须早暴露。
func Resolve(head Manifest, lookup func(id string) (Manifest, error)) (Manifest, error) {
	merged := head
	seen := map[string]bool{head.ID: true}

	current := head
	for current.InheritsFrom != "" {
		parentID := current.InheritsFrom
		if seen[parentID] {
			return Manifest{}, fmt.Errorf("version: 继承链出现环，%q 重复出现: %w", parentID, ErrCycle)
		}
		seen[parentID] = true

		parent, err := lookup(parentID)
		if err != nil {
			return Manifest{}, fmt.Errorf("version: 读取父版本 %q 失败: %w", parentID, err)
		}
		merged = Merge(parent, merged)
		current = parent
	}
	if merged.GameVersion == "" && current.ID != "" {
		// 继承链根部是原版版本，其 id 即 Minecraft 版本号。
		merged.GameVersion = current.ID
	}
	return merged, nil
}
