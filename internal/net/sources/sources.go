// Package sources 负责 Minecraft 官方源、BMCLAPI 与 MirrorZ 的排序和地址生成。
//
// 默认优先 BMCLAPI/MirrorZ，PreferMojang 打开时优先官方源；
// 源按序尝试而非负载均衡，主源可用时不打备用源。
package sources

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// MirrorZMaxAttempts 是单个 BMCLAPI 地址展开的 MirrorZ 镜像尝试次数。
const MirrorZMaxAttempts = 10

// Kind 表示下载资源的类别，决定镜像路径改写规则。
type Kind string

const (
	// KindAuto 按 URL 自动推断资源类别。
	KindAuto Kind = "auto"
	// KindClientJar 表示客户端 jar 等版本对象文件。
	KindClientJar Kind = "client"
	// KindLibrary 表示 Maven 库与 native 文件。
	KindLibrary Kind = "library"
	// KindAssets 表示资源包文件。
	KindAssets Kind = "assets"
	// KindManifest 表示版本清单与 launcher/meta 文件。
	KindManifest Kind = "manifest"
)

const (
	bmclapiPrimary   = "bmclapi2.bangbang93.com"
	bmclapiSecondary = "bmclapi.bangbang93.com"
	mirrorZHost      = "mirrors.cernet.edu.cn"
)

var bmclapiHosts = map[string]bool{
	bmclapiPrimary:   true,
	bmclapiSecondary: true,
}

var officialHosts = map[string]bool{
	"piston-data.mojang.com":           true,
	"piston-meta.mojang.com":           true,
	"launcher.mojang.com":              true,
	"launchermeta.mojang.com":          true,
	"resources.download.minecraft.net": true,
	"libraries.minecraft.net":          true,
}

// 仅走镜像、不回退官方源的加载器域名片段。
var loaderOnlyFragments = []string{"minecraftforge", "fabricmc", "neoforged"}

// IsBMCLAPI 报告地址是否指向 BMCLAPI 节点。
func IsBMCLAPI(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return bmclapiHosts[strings.ToLower(u.Hostname())]
}

// IsMirrorZ 报告地址是否指向 MirrorZ 的 BMCLAPI 镜像。
func IsMirrorZ(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Hostname(), mirrorZHost)
}

// MirrorZURL 将 BMCLAPI 地址转换为第 nth 个 MirrorZ 镜像地址。
//
// 去掉 /maven 或 /libraries 前缀，并以 ?nth=N 轮换节点。
func MirrorZURL(raw string, nth int) (string, bool) {
	if nth < 0 || nth >= MirrorZMaxAttempts || !IsBMCLAPI(raw) {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	path := u.Path
	for _, prefix := range []string{"/maven", "/libraries"} {
		if len(path) > len(prefix) && strings.EqualFold(path[:len(prefix)+1], prefix+"/") {
			path = path[len(prefix):]
			break
		}
	}
	return "https://" + mirrorZHost + "/bmclapi" + path + "?nth=" + strconv.Itoa(nth), true
}

// Order 按 PreferMojang 对候选地址排序并去重，忽略非法地址。
//
// 官方源与镜像源分别保序：PreferMojang 为真时官方源在前，否则镜像源在前。
func Order(urls []string, preferMojang bool) []string {
	var official, mirrors []string
	seen := make(map[string]bool, len(urls))
	for _, raw := range urls {
		u, ok := validHTTP(raw)
		if !ok {
			continue
		}
		clean := strings.TrimSpace(raw)
		if seen[clean] {
			continue
		}
		seen[clean] = true
		if officialHosts[strings.ToLower(u.Hostname())] {
			official = append(official, clean)
		} else {
			mirrors = append(mirrors, clean)
		}
	}
	if preferMojang {
		return append(official, mirrors...)
	}
	return append(mirrors, official...)
}

// For 为指定类别的官方地址生成完整候选列表，包含 BMCLAPI、MirrorZ 与官方源。
//
// 输入非官方地址时原样返回；KindAuto 按主机名与路径推断类别。
func For(kind Kind, raw string, preferMojang bool) []string {
	base := normalize(raw)
	u, ok := validHTTP(base)
	if !ok {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if !officialHosts[host] {
		return []string{base}
	}
	if kind == KindAuto {
		kind = inferKind(host, strings.ToLower(u.Path))
	}

	official := base
	if kind == KindLibrary || kind == KindManifest {
		official = replaceUnlisted(official)
	}
	candidates := []string{official}
	if kind == KindLibrary || kind == KindManifest {
		candidates = appendUnique(candidates, replaceUnlisted(base))
	}

	var mirrors []string
	switch kind {
	case KindAssets:
		mirrors = appendUnique(mirrors, replaceHosts(base, bmclapiPrimary+"/assets"))
	case KindLibrary:
		mirrors = appendUnique(mirrors, replaceHosts(base, bmclapiPrimary+"/maven"))
		mirrors = appendUnique(mirrors, replaceHosts(base, bmclapiPrimary+"/libraries"))
	case KindClientJar, KindManifest:
		mirrors = appendUnique(mirrors, replaceHosts(base, bmclapiPrimary))
	}
	mirrors = slices.DeleteFunc(mirrors, func(s string) bool { return s == "" })

	if kind == KindLibrary || kind == KindManifest {
		for i := range mirrors {
			mirrors[i] = replaceUnlisted(mirrors[i])
		}
	}

	// MirrorZ 按固定尝试次数展开，作为 BMCLAPI 失败后的轮换镜像。
	var mirrorZ []string
	for _, m := range mirrors {
		for nth := 0; nth < MirrorZMaxAttempts; nth++ {
			if mz, ok := MirrorZURL(m, nth); ok {
				mirrorZ = append(mirrorZ, mz)
			}
		}
	}

	// forge/fabric/neoforged 加载器库仅走镜像。
	if kind == KindLibrary && isLoaderOnly(base) {
		candidates = nil
	}
	return Order(append(candidates, append(mirrors, mirrorZ...)...), preferMojang)
}

func validHTTP(raw string) (*url.URL, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" {
		return nil, false
	}
	scheme := strings.ToLower(u.Scheme)
	return u, scheme == "http" || scheme == "https"
}

func normalize(raw string) string {
	for host := range officialHosts {
		if strings.HasPrefix(raw, "http://"+host+"/") {
			return "https://" + host + strings.TrimPrefix(raw, "http://"+host)
		}
	}
	return raw
}

func inferKind(host, path string) Kind {
	if host == "resources.download.minecraft.net" || strings.Contains(path, "/assets/") {
		return KindAssets
	}
	if host == "libraries.minecraft.net" || strings.Contains(path, "/maven/") || strings.Contains(path, "/libraries/") {
		return KindLibrary
	}
	return KindManifest
}

func replaceHosts(raw, replacement string) string {
	for _, host := range []string{
		"https://piston-data.mojang.com",
		"https://piston-meta.mojang.com",
		"https://launcher.mojang.com",
		"https://launchermeta.mojang.com",
		"https://resources.download.minecraft.net",
		"https://libraries.minecraft.net",
	} {
		if strings.HasPrefix(raw, host+"/") {
			return "https://" + replacement + strings.TrimPrefix(raw, host)
		}
	}
	return ""
}

func replaceUnlisted(raw string) string {
	return strings.ReplaceAll(raw,
		"https://zkitefly.github.io/unlisted-versions-of-minecraft",
		"https://alist.8mi.tech/d/mirror/unlisted-versions-of-minecraft/Auto")
}

func isLoaderOnly(raw string) bool {
	for _, fragment := range loaderOnlyFragments {
		if strings.Contains(strings.ToLower(raw), fragment) {
			return true
		}
	}
	return false
}

func appendUnique(list []string, item string) []string {
	for _, existing := range list {
		if existing == item {
			return list
		}
	}
	return append(list, item)
}
