package install

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/NoelOrin/kusa/internal/mc/loader"
)

// Selection 是一次安装的加载器与附属组件选择；Evaluate 只读取它，不碰 IO。
type Selection struct {
	// MainLoader 是主加载器；Vanilla 表示原版。
	MainLoader loader.Kind
	// LoaderVersion 是主加载器版本，用于 OptiFine 要求精确匹配。
	LoaderVersion string
	// AdditionalLoaders 是同时勾选的其他主加载器，用于互斥校验。
	AdditionalLoaders []loader.Kind
	// GameVersion 是所基于的原版版本，如 "1.20.4"。
	GameVersion string
	// OptiFine 是 OptiFine 版本；非空表示叠加。
	OptiFine string
	// LiteLoader 是 LiteLoader 版本；非空表示叠加。
	LiteLoader string
	// OptiFineForgeRequirement 是 OptiFine 要求的 Forge 版本或修订号；空表示不限制 Forge。
	OptiFineForgeRequirement string
	// OptiFineNeoForgeRequirement 是 OptiFine 要求的 NeoForge 版本或修订号。
	OptiFineNeoForgeRequirement string
	// OptiFabric 是 OptiFabric 版本；非空表示已选择。
	OptiFabric string
	// FabricAPI 是 Fabric API 版本；非空表示已选择。
	FabricAPI string
	// LegacyFabricAPI 是 Legacy Fabric API 版本；非空表示已选择。
	LegacyFabricAPI string
}

// Warning 是结构化安装警告；Code 为文案 key，由 ui/i18n 渲染。
type Warning struct {
	Code string
	Args map[string]string
}

// Compatibility 是兼容评估结果；Conflict 非 nil 时必须拒绝安装。
type Compatibility struct {
	Conflict error
	Warnings []Warning
}

// Evaluate 纯函数评估加载器组合的物理互斥与安装警告。
// McInstallPipeline.GetCombinationError 与 LoaderCompatibilityEvaluator。
func Evaluate(s Selection) Compatibility {
	main := selectedMainLoaders(s)
	var c Compatibility
	conflict := func(format string, args ...any) {
		if c.Conflict == nil {
			c.Conflict = fmt.Errorf("install: %w: %s", ErrIncompatible, fmt.Sprintf(format, args...))
		}
	}
	has := func(k loader.Kind) bool {
		for _, name := range main {
			if name == mainLoaderName(k) {
				return true
			}
		}
		return false
	}

	if len(main) > 1 {
		conflict("主加载器互斥：%s", strings.Join(main, "、"))
		return c
	}

	hasForge := has(loader.Forge)
	hasNeoForge := has(loader.NeoForge)
	hasFabric := has(loader.Fabric)
	hasLegacyFabric := has(loader.Kind("legacyfabric"))
	hasLiteLoader := s.LiteLoader != "" || s.MainLoader == loader.LiteLoader
	for _, extra := range s.AdditionalLoaders {
		if extra == loader.LiteLoader {
			hasLiteLoader = true
		}
	}
	hasLabyMod := has(loader.Kind("labymod"))
	hasOptiFine := s.OptiFine != ""
	args := map[string]string{
		"gameVersion":   s.GameVersion,
		"mainLoader":    string(s.MainLoader),
		"loaderVersion": s.LoaderVersion,
	}
	warn := func(code string) {
		c.Warnings = append(c.Warnings, Warning{Code: code, Args: args})
	}

	if s.OptiFabric != "" && (!hasFabric || !hasOptiFine) {
		conflict("OptiFabric 需要同时选择 Fabric 与 OptiFine")
	}
	if hasLiteLoader && (hasNeoForge || hasLegacyFabric || hasLabyMod) {
		conflict("LiteLoader 与所选主加载器互斥")
	}

	if hasOptiFine {
		if hasLabyMod {
			conflict("OptiFine 与 LabyMod 互斥")
		}
		if hasForge && s.OptiFineNeoForgeRequirement != "" {
			conflict("OptiFine 仅兼容 NeoForge，不能与 Forge 共存")
		}
		if hasNeoForge && s.OptiFineForgeRequirement != "" {
			conflict("OptiFine 仅兼容 Forge，不能与 NeoForge 共存")
		}
		if hasNeoForge && !optiFineNeoForgeMatches(s.OptiFineNeoForgeRequirement, s.LoaderVersion) {
			conflict("OptiFine 要求的 NeoForge 版本 %q 与所选 %q 不匹配", s.OptiFineNeoForgeRequirement, s.LoaderVersion)
		}
		if hasForge && !optiFineForgeMatches(s.OptiFineForgeRequirement, s.LoaderVersion) {
			conflict("OptiFine 要求的 Forge 版本 %q 与所选 %q 不匹配", s.OptiFineForgeRequirement, s.LoaderVersion)
		}
		if (hasFabric || hasLegacyFabric) && versionAtLeast(s.GameVersion, 1, 20, 5) {
			conflict("1.20.5 及以上版本的 OptiFine 与 Fabric 互斥")
		}
	}

	if c.Conflict != nil {
		return c
	}

	if hasFabric && s.FabricAPI == "" {
		warn("install.warning.fabric_api")
	}
	if hasLegacyFabric && s.LegacyFabricAPI == "" {
		warn("install.warning.legacy_fabric_api")
	}
	if (hasFabric || hasLegacyFabric) && hasOptiFine && s.OptiFabric == "" {
		switch {
		case versionInRange(s.GameVersion, 1, 14, 15):
			warn("install.warning.optifabric_old")
		case hasLegacyFabric:
			warn("install.warning.legacy_optifabric")
		default:
			warn("install.warning.optifabric")
		}
	}
	if versionAtLeast(s.GameVersion, 1, 16, 0) && hasOptiFine && (hasForge || hasFabric) {
		warn("install.warning.mod_optifine")
	}
	return c
}

// selectedMainLoaders 返回按主加载器顺序排列的名字，保留勾选顺序以便报错可读。
func selectedMainLoaders(s Selection) []string {
	var out []string
	add := func(k loader.Kind) {
		// LiteLoader 是叠加加载器，不属于互斥的主加载器集合。
		if k == loader.Kind("liteloader") {
			return
		}
		name := mainLoaderName(k)
		if name == "" {
			return
		}
		for _, existing := range out {
			if existing == name {
				return
			}
		}
		out = append(out, name)
	}
	add(s.MainLoader)
	for _, k := range s.AdditionalLoaders {
		add(k)
	}
	return out
}

func mainLoaderName(k loader.Kind) string {
	switch k {
	case loader.Forge:
		return "Forge"
	case loader.NeoForge:
		return "NeoForge"
	case loader.Fabric:
		return "Fabric"
	case loader.Kind("legacyfabric"):
		return "Legacy Fabric"
	case loader.Kind("labymod"):
		return "LabyMod"
	case loader.Kind("liteloader"):
		return "LiteLoader"
	case loader.Quilt:
		return "Quilt"
	default:
		return ""
	}
}

// optiFineForgeMatches 判断 OptiFine 与 Forge 版本是否兼容：
// 空要求表示兼容任意 Forge；带点号要求精确版本；纯数字要求匹配 Forge 修订号。
func optiFineForgeMatches(required, forging string) bool {
	if required == "" {
		return true
	}
	if strings.Contains(required, ".") {
		return forging == required || strings.HasSuffix(forging, "-"+required)
	}
	want, err := strconv.Atoi(required)
	if err != nil {
		return false
	}
	got, ok := forgeRevision(forging)
	return ok && got == want
}

// optiFineNeoForgeMatches 判断 OptiFine 与 NeoForge 版本是否兼容：
// 带点号要求精确版本；纯数字要求匹配末段修订号。
func optiFineNeoForgeMatches(required, neoForge string) bool {
	if required == "" {
		return false
	}
	if strings.Contains(required, ".") {
		return neoForge == required || strings.HasSuffix(neoForge, "-"+required)
	}
	want, err := strconv.Atoi(required)
	if err != nil {
		return false
	}
	got, ok := lastNumericSegment(neoForge)
	return ok && got == want
}

func forgeRevision(v string) (int, bool) {
	if _, after, found := strings.Cut(v, "-"); found {
		return firstNumericSegment(after)
	}
	return firstNumericSegment(v)
}

func firstNumericSegment(v string) (int, bool) {
	for _, part := range strings.FieldsFunc(v, func(r rune) bool {
		return r == '.' || r == '-' || r == '_'
	}) {
		if n, err := strconv.Atoi(part); err == nil {
			return n, true
		}
	}
	return 0, false
}

func lastNumericSegment(v string) (int, bool) {
	parts := strings.FieldsFunc(v, func(r rune) bool {
		return r == '.' || r == '-' || r == '_'
	})
	for i := len(parts) - 1; i >= 0; i-- {
		if n, err := strconv.Atoi(parts[i]); err == nil {
			return n, true
		}
	}
	return 0, false
}

// versionAtLeast 判断 gameVersion 是否不低于 major.minor.patch。
func versionAtLeast(gameVersion string, major, minor, patch int) bool {
	parts := versionNumbers(gameVersion)
	want := []int{major, minor, patch}
	for i := range want {
		got := 0
		if i < len(parts) {
			got = parts[i]
		}
		if got != want[i] {
			return got > want[i]
		}
	}
	return true
}

func versionInRange(gameVersion string, major, minMinor, maxMinor int) bool {
	parts := versionNumbers(gameVersion)
	if len(parts) < 2 || parts[0] != major {
		return false
	}
	return parts[1] >= minMinor && parts[1] <= maxMinor
}

// AutoSelectAddon 报告附加组件是否应在选中对应加载器时自动选择最新兼容文件。
// OptiFabric 在 1.14-1.15 需要手动使用 OptiFabric Origins，与 PCL CE 一致不自动选择。
func AutoSelectAddon(kind, gameVersion string) bool {
	if kind == "optifabric" {
		return !versionInRange(gameVersion, 1, 14, 15)
	}
	return true
}

func versionNumbers(v string) []int {
	first, _, _ := strings.Cut(v, "-")
	var out []int
	for _, part := range strings.Split(first, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			break
		}
		out = append(out, n)
	}
	return out
}
