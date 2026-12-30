package loader

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	optiFineForgeRe = regexp.MustCompile(`colForge'>([^<]*)`)
	optiFineDateRe  = regexp.MustCompile(`colDate'>([^<]+)`)
	optiFineNameRe  = regexp.MustCompile(`OptiFine_([0-9A-Za-z_.]+)\.jar"`)
	optiFineLinkRe  = regexp.MustCompile(`downloadx\?f=[^"']+`)
)

// optifineResolver 处理 OptiFine 的版本列表、兼容字段与安装器/旧版清单生成。
type optifineResolver struct {
	env
}

// Kind 返回解析器对应的加载器类型。
func (r *optifineResolver) Kind() Kind { return OptiFine }

// Versions 获取指定游戏版本的 OptiFine 列表。
func (r *optifineResolver) Versions(ctx context.Context, gameVersion string) ([]Entry, error) {
	if strings.TrimSpace(gameVersion) == "" {
		return nil, fmt.Errorf("loader: OptiFine 需要游戏版本")
	}
	game := normalizeGameVersion(gameVersion)
	official := []string{"https://optifine.net/downloads"}
	mirror := []string{"https://bmclapi2.bangbang93.com/optifine/versionList"}
	datas, fromOfficial, err := r.fetchGroups(ctx, official, mirror)
	if err != nil {
		return nil, fmt.Errorf("loader: 获取 OptiFine 版本列表失败: %w", err)
	}
	var entries []Entry
	if fromOfficial {
		entries, err = parseOptiFineOfficialHTML(datas[0], game)
	} else {
		entries, err = parseOptiFineBMCLAPI(datas[0], game)
	}
	if err != nil {
		return nil, fmt.Errorf("loader: 解析 OptiFine 版本列表失败: %w", err)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("loader: OptiFine %s 没有可用版本: %w", gameVersion, ErrNotFound)
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return compareOptiFineEntries(entries[i], entries[j]) > 0
	})
	return entries, nil
}

// compareOptiFineEntries 先比较游戏版本，再比较 OptiFine 后缀。
func compareOptiFineEntries(a, b Entry) int {
	gi := strings.Index(a.Version, "-OptiFine_")
	if gi >= 0 {
		gameA := a.Version[:gi]
		gameB := b.Version
		if gb := strings.Index(b.Version, "-OptiFine_"); gb >= 0 {
			gameB = b.Version[:gb]
		}
		pa, pb := parseVersionParts(gameA), parseVersionParts(gameB)
		for i := range pa {
			if pa[i] != pb[i] {
				if pa[i] < pb[i] {
					return -1
				}
				return 1
			}
		}
	}
	return strings.Compare(a.Version, b.Version)
}

// parseOptiFineOfficialHTML 解析 optifine.net/downloads 的版本表。
func parseOptiFineOfficialHTML(data []byte, gameVersion string) ([]Entry, error) {
	page := string(data)
	forgeMatches := optiFineForgeRe.FindAllStringSubmatch(page, -1)
	dateMatches := optiFineDateRe.FindAllStringSubmatch(page, -1)
	nameMatches := optiFineNameRe.FindAllStringSubmatch(page, -1)
	if len(dateMatches) != len(nameMatches) || len(forgeMatches) != len(nameMatches) {
		return nil, fmt.Errorf("loader: OptiFine 版本表字段数量不一致（名称 %d、日期 %d、兼容 %d）", len(nameMatches), len(dateMatches), len(forgeMatches))
	}
	entries := make([]Entry, 0, len(nameMatches))
	for i := range nameMatches {
		rawName := nameMatches[i][1]
		spaced := strings.ReplaceAll(rawName, "_", " ")
		inherit := normalizeGameVersion(strings.Split(spaced, " ")[0])
		if inherit != gameVersion {
			continue
		}
		preview := strings.Contains(strings.ToLower(spaced), "pre")
		displayName := strings.ReplaceAll(strings.ReplaceAll(spaced, "HD U ", ""), ".0 ", " ")
		nameFile := "OptiFine_" + rawName + ".jar"
		if preview {
			nameFile = "preview_" + nameFile
		}
		suffix := strings.ReplaceAll(strings.TrimPrefix(rawName, inherit+"_"), ".0_", "_")
		version := inherit + "-OptiFine_" + suffix
		var releaseTime time.Time
		var parseErr error
		for _, layout := range []string{"2.1.2006", "02.1.2006", "2.01.2006", "02.01.2006"} {
			releaseTime, parseErr = time.Parse(layout, strings.TrimSpace(dateMatches[i][1]))
			if parseErr == nil {
				break
			}
		}
		if parseErr != nil {
			return nil, fmt.Errorf("loader: 解析 OptiFine 发布时间 %q 失败: %w", dateMatches[i][1], parseErr)
		}
		forge, neo := parseOptiFineCompat(forgeMatches[i][1])
		releaseType := "stable"
		if preview {
			releaseType = "beta"
		}
		entry := Entry{
			Kind:                    OptiFine,
			GameVersion:             inherit,
			Version:                 version,
			ReleaseType:             releaseType,
			RequiredForgeVersion:    forge,
			RequiredNeoForgeVersion: neo,
			ReleaseTime:             releaseTime.UTC().Format("2006-01-02"),
			FileName:                nameFile,
			DisplayName:             displayName,
		}
		entry.URL, entry.InstallerJarURL = optiFineBMCLURL(entry)
		entries = append(entries, entry)
	}
	return entries, nil
}

// parseOptiFineBMCLAPI 解析 BMCLAPI 的 OptiFine 版本数组。
func parseOptiFineBMCLAPI(data []byte, gameVersion string) ([]Entry, error) {
	var raw []struct {
		MCVersion string `json:"mcversion"`
		Type      string `json:"type"`
		Patch     string `json:"patch"`
		FileName  string `json:"filename"`
		Forge     string `json:"forge"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("loader: 解析 BMCLAPI OptiFine 版本列表失败: %w", err)
	}
	entries := make([]Entry, 0, len(raw))
	for _, item := range raw {
		if item.MCVersion == "" {
			continue
		}
		inherit := normalizeGameVersion(item.MCVersion)
		if inherit != gameVersion {
			continue
		}
		displayName := (inherit + strings.ReplaceAll(strings.ReplaceAll(item.Type, "HD_U", ""), "_", " ") + " " + item.Patch)
		displayName = strings.ReplaceAll(displayName, ".0 ", " ")
		suffix := strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(item.Type+" "+item.Patch, ".0 ", " "), " ", "_"), inherit+"_", "")
		preview := strings.Contains(strings.ToLower(item.Patch), "pre")
		forge, neo := parseOptiFineCompat(item.Forge)
		releaseType := "stable"
		if preview {
			releaseType = "beta"
		}
		entry := Entry{
			Kind:                    OptiFine,
			GameVersion:             inherit,
			Version:                 inherit + "-OptiFine_" + suffix,
			ReleaseType:             releaseType,
			RequiredForgeVersion:    forge,
			RequiredNeoForgeVersion: neo,
			FileName:                item.FileName,
			DisplayName:             displayName,
		}
		entry.URL, entry.InstallerJarURL = optiFineBMCLURL(entry)
		entries = append(entries, entry)
	}
	return entries, nil
}

// parseOptiFineCompat 解析官方/BMCLAPI 的 Forge/NeoForge 兼容字段。
func parseOptiFineCompat(raw string) (forge, neo string) {
	cleaned := strings.ReplaceAll(strings.ReplaceAll(raw, "Forge ", ""), "#", "")
	if strings.Contains(cleaned, "N/A") {
		return "", ""
	}
	if strings.HasPrefix(strings.ToLower(cleaned), "neo") {
		return "", strings.TrimSpace(cleaned[3:])
	}
	return cleaned, ""
}

// optiFineBMCLURL 生成 BMCLAPI 的 OptiFine 下载地址。
func optiFineBMCLURL(entry Entry) (string, string) {
	inherit := entry.GameVersion
	if inherit == "1.8" || inherit == "1.9" {
		inherit += ".0"
	}
	suffix := strings.TrimPrefix(entry.DisplayName, entry.GameVersion+" ")
	var url string
	if entry.ReleaseType == "beta" {
		url = fmt.Sprintf("https://bmclapi2.bangbang93.com/optifine/%s/HD_U_%s", inherit, strings.ReplaceAll(suffix, " ", "/"))
	} else {
		url = fmt.Sprintf("https://bmclapi2.bangbang93.com/optifine/%s/HD_U/%s", inherit, suffix)
	}
	return url, url
}

// Resolve 生成 OptiFine 的安装器步骤或旧版直出清单。
func (r *optifineResolver) Resolve(ctx context.Context, spec Spec, opts ResolveOptions) (Profile, error) {
	if err := spec.Validate(); err != nil {
		return Profile{}, err
	}
	if spec.Kind != OptiFine {
		return Profile{}, fmt.Errorf("loader: OptiFine 解析器不能处理 %s: %w", spec.Kind, ErrUnsupported)
	}
	entries, err := r.Versions(ctx, spec.GameVersion)
	if err != nil {
		return Profile{}, err
	}
	loaderVersion := spec.LoaderVersion
	if loaderVersion == "" {
		loaderVersion = selectDefaultEntry(entries).Version
	}
	var target *Entry
	for i := range entries {
		suffix := ""
		if idx := strings.Index(entries[i].Version, "-OptiFine_"); idx >= 0 {
			suffix = entries[i].Version[idx+len("-OptiFine_"):]
		}
		if entries[i].Version == loaderVersion || suffix == loaderVersion || entries[i].FileName == loaderVersion {
			target = &entries[i]
			break
		}
	}
	if target == nil {
		return Profile{}, fmt.Errorf("loader: OptiFine %s 未找到版本 %s: %w", spec.GameVersion, loaderVersion, ErrNotFound)
	}
	if strings.TrimSpace(opts.GameDir) == "" {
		return Profile{}, fmt.Errorf("loader: OptiFine 需要 GameDir")
	}
	suffix := strings.TrimPrefix(target.Version, target.GameVersion+"-OptiFine_")
	officialURL := ""
	if data, err := r.fetcher.Fetch(ctx, "https://optifine.net/adloadx?f="+target.FileName); err == nil {
		if link := optiFineLinkRe.FindString(string(data)); link != "" {
			officialURL = "https://optifine.net/" + link
		}
	} else if ctx.Err() != nil {
		return Profile{}, ctx.Err()
	}
	mirrorURL, _ := optiFineBMCLURL(*target)
	var urls []string
	if r.preferMojang && officialURL != "" {
		urls = append(urls, officialURL, mirrorURL)
	} else {
		urls = append(urls, mirrorURL)
		if officialURL != "" {
			urls = append(urls, officialURL)
		}
	}
	artifact := Artifact{URL: urls[0], Mirrors: urls[1:]}
	resolved := spec
	resolved.GameVersion = target.GameVersion
	resolved.LoaderVersion = suffix

	modern := strings.Contains(target.GameVersion, "w") || gameAtLeast(target.GameVersion, "1.14")
	if modern {
		if strings.TrimSpace(opts.CacheDir) == "" {
			return Profile{}, fmt.Errorf("loader: OptiFine 安装器需要 CacheDir")
		}
		artifact.Dest = installerDest(opts.CacheDir, target.FileName)
		id := resolved.VersionID()
		step := InstallerStep{
			Jar:            artifact,
			WorkDir:        opts.GameDir,
			ExpectManifest: versionsManifestPath(opts.GameDir, id),
		}
		return Profile{
			Kind:          OptiFine,
			VersionID:     id,
			GameVersion:   target.GameVersion,
			LoaderVersion: suffix,
			Artifacts:     []Artifact{artifact},
			Steps:         []InstallerStep{step},
		}, nil
	}

	versionFromFile := strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(target.FileName, "OptiFine_", ""), ".jar", ""), "preview_", "")
	targetName := strings.ReplaceAll(strings.ReplaceAll(target.FileName, "OptiFine_", "OptiFine-"), "preview_", "")
	artifact.Dest = filepath.Join(opts.GameDir, "libraries", "optifine", "OptiFine", versionFromFile, targetName)
	manifest, err := buildLegacyOptiFineManifest(*target, versionFromFile)
	if err != nil {
		return Profile{}, err
	}
	profile, err := directProfile(resolved, manifest)
	if err != nil {
		return Profile{}, fmt.Errorf("loader: 生成旧版 OptiFine 清单失败: %w", err)
	}
	profile.Artifacts = []Artifact{artifact}
	return profile, nil
}

// buildLegacyOptiFineManifest 生成旧版（<1.14）OptiFine 直出清单。
func buildLegacyOptiFineManifest(entry Entry, version string) ([]byte, error) {
	releaseDate := entry.ReleaseTime
	if releaseDate == "" {
		releaseDate = time.Now().Format("2006-01-02")
	}
	timestamp := releaseDate + "T23:33:33+08:00"
	manifest := map[string]any{
		"id":           entry.Version,
		"inheritsFrom": entry.GameVersion,
		"time":         timestamp,
		"releaseTime":  timestamp,
		"type":         "release",
		"mainClass":    "net.minecraft.launchwrapper.Launch",
		"libraries": []map[string]string{
			{"name": "optifine:OptiFine:" + version},
			{"name": "net.minecraft:launchwrapper:1.12"},
		},
	}
	if gameAtLeast(entry.GameVersion, "1.13") {
		manifest["minimumLauncherVersion"] = "21"
		manifest["arguments"] = map[string]any{"game": []string{"--tweakClass", "optifine.OptiFineTweaker"}}
	} else {
		manifest["minimumLauncherVersion"] = 18
		manifest["minecraftArguments"] = "--tweakClass optifine.OptiFineTweaker"
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		return nil, fmt.Errorf("loader: 序列化 OptiFine 清单失败: %w", errors.Join(ErrInvalidProfile, err))
	}
	return data, nil
}
