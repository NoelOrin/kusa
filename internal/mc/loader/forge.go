package loader

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	forgeVersionNameRe = regexp.MustCompile(`(?s)[^(0-9)]+([0-9][0-9.]*)`)
	forgeHashRe        = regexp.MustCompile(`MD5:</strong> ([^<]+)`)
	forgeTimeRe        = regexp.MustCompile(`"download-time" title="([^"]+)"`)
)

// forgeResolver 处理 Forge 的版本列表、官方安装器与旧版产物。
type forgeResolver struct {
	env
}

// Kind 返回解析器对应的加载器类型。
func (r *forgeResolver) Kind() Kind { return Forge }

// Versions 获取指定游戏版本的 Forge 列表。
func (r *forgeResolver) Versions(ctx context.Context, gameVersion string) ([]Entry, error) {
	if strings.TrimSpace(gameVersion) == "" {
		return nil, fmt.Errorf("loader: Forge 需要游戏版本")
	}
	inherit := strings.ReplaceAll(gameVersion, "-", "_")
	official := []string{fmt.Sprintf("https://files.minecraftforge.net/maven/net/minecraftforge/forge/index_%s.html", inherit)}
	mirror := []string{fmt.Sprintf("https://bmclapi2.bangbang93.com/forge/minecraft/%s", inherit)}
	datas, fromOfficial, err := r.fetchGroups(ctx, official, mirror)
	if err != nil {
		return nil, fmt.Errorf("loader: 获取 Forge 版本列表失败: %w", err)
	}
	var entries []Entry
	if fromOfficial {
		entries, err = parseForgeOfficialHTML(datas[0], gameVersion)
	} else {
		entries, err = parseForgeBMCLAPI(datas[0], gameVersion)
	}
	if err != nil {
		return nil, fmt.Errorf("loader: 解析 Forge 版本列表失败: %w", err)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("loader: Forge %s 没有可用版本: %w", gameVersion, ErrNotFound)
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return compareVersionStrings(entries[i].Version, entries[j].Version) > 0
	})
	for i := range entries {
		injectForgeURLs(&entries[i], r.preferMojang)
	}
	return entries, nil
}

// Resolve 生成 Forge 安装器产物与安装步骤。
func (r *forgeResolver) Resolve(ctx context.Context, spec Spec, opts ResolveOptions) (Profile, error) {
	if err := spec.Validate(); err != nil {
		return Profile{}, err
	}
	if spec.Kind != Forge {
		return Profile{}, fmt.Errorf("loader: Forge 解析器不能处理 %s: %w", spec.Kind, ErrUnsupported)
	}
	entries, err := r.Versions(ctx, spec.GameVersion)
	if err != nil {
		return Profile{}, err
	}
	loaderVersion := strings.TrimPrefix(spec.LoaderVersion, spec.GameVersion+"-")
	if loaderVersion == "" {
		loaderVersion = selectDefaultEntry(entries).Version
	}
	var target *Entry
	for i := range entries {
		if entries[i].Version == loaderVersion {
			target = &entries[i]
			break
		}
	}
	if target == nil {
		return Profile{}, fmt.Errorf("loader: Forge %s 未找到版本 %s: %w", spec.GameVersion, loaderVersion, ErrNotFound)
	}
	category := target.Category
	if category != "installer" {
		return Profile{}, fmt.Errorf("loader: Forge %s 为 %s 产物，不支持现代安装器流程: %w", target.Version, category, ErrUnsupported)
	}
	if strings.TrimSpace(opts.GameDir) == "" || strings.TrimSpace(opts.CacheDir) == "" {
		return Profile{}, fmt.Errorf("loader: Forge 安装器需要 GameDir 与 CacheDir")
	}
	officialURL, mirrorURL := forgeArtifactURLs(*target)
	primary, mirrors := chooseSource(r.preferMojang, officialURL, mirrorURL)
	fileName := fmt.Sprintf("forge-%s-%s-installer.jar", strings.ReplaceAll(spec.GameVersion, "-", "_"), forgeFileVersion(*target))
	artifact := Artifact{
		URL:     primary,
		Mirrors: mirrors,
		Dest:    installerDest(opts.CacheDir, fileName),
		SHA1:    target.SHA1,
		Size:    target.Size,
	}
	resolved := spec
	resolved.LoaderVersion = target.Version
	id := resolved.VersionID()
	step := InstallerStep{
		Jar:            artifact,
		Args:           []string{"--installClient", opts.GameDir},
		WorkDir:        opts.GameDir,
		ExpectManifest: versionsManifestPath(opts.GameDir, id),
	}
	return Profile{
		Kind:          Forge,
		VersionID:     id,
		GameVersion:   spec.GameVersion,
		LoaderVersion: target.Version,
		Artifacts:     []Artifact{artifact},
		Steps:         []InstallerStep{step},
	}, nil
}

// parseForgeOfficialHTML 解析 files.minecraftforge.net 的版本索引页。
func parseForgeOfficialHTML(data []byte, gameVersion string) ([]Entry, error) {
	page := string(data)
	if idx := strings.LastIndex(page, "</table>"); idx >= 0 {
		page = page[:idx]
	}
	segments := strings.Split(page, `<td class="download-version`)
	entries := make([]Entry, 0, len(segments)-1)
	for _, segment := range segments[1:] {
		nameMatch := forgeVersionNameRe.FindStringSubmatch(segment)
		if len(nameMatch) < 2 {
			continue
		}
		version := strings.TrimRight(nameMatch[1], ".")
		if version == "" {
			continue
		}
		category := ""
		marker := ""
		switch {
		case strings.Contains(segment, `classifier-installer"`):
			category, marker = "installer", "installer.jar"
		case strings.Contains(segment, `classifier-universal"`):
			category, marker = "universal", "universal.zip"
		case strings.Contains(segment, "client.zip"):
			category, marker = "client", "client.zip"
		default:
			continue
		}
		markerIdx := strings.Index(segment, marker)
		if markerIdx < 0 {
			continue
		}
		hash := ""
		if hm := forgeHashRe.FindStringSubmatch(segment[markerIdx:]); len(hm) > 1 {
			hash = strings.TrimSpace(hm[1])
		}
		branch := ""
		branchRe := regexp.MustCompile(`-` + regexp.QuoteMeta(version) + `-([^-"]+)-[a-z]+\.[a-z]{3}`)
		if bm := branchRe.FindStringSubmatch(segment); len(bm) > 1 {
			branch = bm[1]
		}
		timeMatch := forgeTimeRe.FindStringSubmatch(segment)
		if len(timeMatch) < 2 {
			continue
		}
		parsedTime, err := time.Parse("2006-01-02 15:04:05", timeMatch[1])
		if err != nil {
			return nil, fmt.Errorf("loader: 解析 Forge 发布时间 %q 失败: %w", timeMatch[1], err)
		}
		releaseType := "stable"
		if strings.Contains(strings.ToLower(version), "pre") {
			releaseType = "beta"
		}
		entries = append(entries, Entry{
			Kind:        Forge,
			GameVersion: gameVersion,
			Version:     version,
			ReleaseType: releaseType,
			SHA1:        hash,
			Category:    category,
			ReleaseTime: parsedTime.UTC().Format(time.RFC3339),
			Branch:      normalizeForgeBranch(gameVersion, version, branch),
			Recommended: strings.Contains(segment, "promo-recommended"),
		})
	}
	return entries, nil
}

// parseForgeBMCLAPI 解析 BMCLAPI 的 Forge 版本 JSON 数组。
func parseForgeBMCLAPI(data []byte, gameVersion string) ([]Entry, error) {
	var raw []struct {
		Version  string `json:"version"`
		Branch   string `json:"branch"`
		Modified string `json:"modified"`
		Files    []struct {
			Format   string `json:"format"`
			Category string `json:"category"`
			Hash     string `json:"hash"`
		} `json:"files"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("loader: 解析 BMCLAPI Forge 版本列表失败: %w", err)
	}
	entries := make([]Entry, 0, len(raw))
	for _, item := range raw {
		if item.Version == "" {
			continue
		}
		category := "unknown"
		hash := ""
		priority := -1
		for _, file := range item.Files {
			switch file.Category {
			case "installer":
				if file.Format == "jar" && priority < 2 {
					category, hash, priority = "installer", file.Hash, 2
				}
			case "universal":
				if file.Format == "zip" && priority < 1 {
					category, hash, priority = "universal", file.Hash, 1
				}
			case "client":
				if file.Format == "zip" && priority < 0 {
					category, hash, priority = "client", file.Hash, 0
				}
			}
		}
		releaseTime := ""
		if item.Modified != "" {
			parsed, err := time.Parse(time.RFC3339, item.Modified)
			if err != nil {
				return nil, fmt.Errorf("loader: 解析 Forge 修改时间 %q 失败: %w", item.Modified, err)
			}
			releaseTime = parsed.UTC().Format(time.RFC3339)
		}
		releaseType := "stable"
		if strings.Contains(strings.ToLower(item.Version), "pre") {
			releaseType = "beta"
		}
		entries = append(entries, Entry{
			Kind:        Forge,
			GameVersion: gameVersion,
			Version:     item.Version,
			ReleaseType: releaseType,
			SHA1:        hash,
			Category:    category,
			ReleaseTime: releaseTime,
			Branch:      normalizeForgeBranch(gameVersion, item.Version, item.Branch),
		})
	}
	return entries, nil
}

// normalizeForgeBranch 补齐 Forge 的分支名。
func normalizeForgeBranch(gameVersion, version, branch string) string {
	switch version {
	case "11.15.1.2318", "11.15.1.1902", "11.15.1.1890":
		return "1.8.9"
	}
	if branch == "" && gameVersion == "1.7.10" {
		parts := strings.Split(version, ".")
		if len(parts) >= 4 {
			if n, err := strconv.Atoi(parts[3]); err == nil && n >= 1300 {
				return "1.7.10"
			}
		}
	}
	return branch
}

// forgeFileVersion 返回带分支后缀的文件版本名。
func forgeFileVersion(entry Entry) string {
	if entry.Branch == "" {
		return entry.Version
	}
	return entry.Version + "-" + entry.Branch
}

// forgeArtifactURLs 返回 Forge 产物在官方源与 BMCLAPI 的地址。
func forgeArtifactURLs(entry Entry) (string, string) {
	inherit := strings.ReplaceAll(entry.GameVersion, "-", "_")
	fileVersion := forgeFileVersion(entry)
	category := entry.Category
	if category == "" {
		category = "installer"
	}
	ext := "jar"
	if category != "installer" {
		ext = "zip"
	}
	relative := fmt.Sprintf("net/minecraftforge/forge/%s-%s/forge-%s-%s-%s.%s", inherit, fileVersion, inherit, fileVersion, category, ext)
	return "https://files.minecraftforge.net/maven/" + relative, "https://bmclapi2.bangbang93.com/maven/" + relative
}

// injectForgeURLs 把主产物地址写入条目。
func injectForgeURLs(entry *Entry, preferMojang bool) {
	official, mirror := forgeArtifactURLs(*entry)
	primary, _ := chooseSource(preferMojang, official, mirror)
	entry.URL = primary
	entry.InstallerJarURL = primary
}

// versionsManifestPath 返回版本目录下 <id>.json 的路径。
func versionsManifestPath(gameDir, id string) string {
	if strings.TrimSpace(gameDir) == "" {
		return ""
	}
	return filepath.Join(gameDir, "versions", id, id+".json")
}
