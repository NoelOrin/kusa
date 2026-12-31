package comp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// CheckModUpdates 检查本地模组文件的可用更新。
// Modrinth 按 SHA1 批量匹配并查询兼容更新；CurseForge 用指纹匹配，缺少 API key 时跳过。
// 返回结果按输入文件顺序；无法匹配的模组 Source 为空且 HasUpdate 为 false。
func (c *Client) CheckModUpdates(ctx context.Context, files []LocalModFile, gameVersion, loader string) ([]ModUpdate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	results := make([]ModUpdate, len(files))
	for i, file := range files {
		results[i].FileName = file.FileName
	}
	if len(files) == 0 {
		return results, nil
	}
	var hashes []string
	seen := map[string]bool{}
	for _, file := range files {
		if file.SHA1 != "" && !seen[file.SHA1] {
			seen[file.SHA1] = true
			hashes = append(hashes, file.SHA1)
		}
	}
	matched := map[int]bool{}
	if len(hashes) > 0 {
		var current map[string]modrinthVersion
		body := map[string]any{"hashes": hashes, "algorithm": "sha1"}
		if err := c.api.doJSON(ctx, http.MethodPost, joinURL(c.api.ModrinthBaseURL, "/v2/version_files"), nil, body, &current); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
		var updates map[string]modrinthVersion
		if len(current) > 0 {
			updateBody := map[string]any{"hashes": hashes, "algorithm": "sha1"}
			if gameVersion != "" {
				updateBody["game_versions"] = []string{gameVersion}
			}
			if loader != "" {
				updateBody["loaders"] = []string{strings.ToLower(loader)}
			}
			if err := c.api.doJSON(ctx, http.MethodPost, joinURL(c.api.ModrinthBaseURL, "/v2/version_files/update"), nil, updateBody, &updates); err != nil {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
			}
		}
		if len(current) > 0 {
			titles := c.modrinthProjectTitles(ctx, current)
			for i, local := range files {
				cur, ok := current[local.SHA1]
				if !ok {
					continue
				}
				result := ModUpdate{
					FileName: local.FileName, Source: Modrinth, ProjectID: cur.ProjectID,
					ProjectTitle: titles[cur.ProjectID], InstalledVersion: cur.VersionNumber,
				}
				if latest, ok := updates[local.SHA1]; ok {
					file, err := mapModrinthVersion(latest)
					if err != nil {
						return nil, err
					}
					result.LatestVersion = latest.VersionNumber
					result.LatestFileID = file.ID
					result.LatestURL = file.URL
					result.LatestSHA1 = file.SHA1
					result.LatestSize = file.Size
					result.HasUpdate = latest.ID != cur.ID && file.SHA1 != local.SHA1
				}
				results[i] = result
				matched[i] = true
			}
		}
	}

	if err := c.checkCurseForgeUpdates(ctx, files, results, matched, gameVersion, loader); err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return results, nil
}

// modrinthProjectTitles 批量获取 Modrinth 项目标题；失败时返回空表，不阻断更新检查。
func (c *Client) modrinthProjectTitles(ctx context.Context, versions map[string]modrinthVersion) map[string]string {
	titles := map[string]string{}
	idSet := map[string]bool{}
	for _, version := range versions {
		if version.ProjectID != "" {
			idSet[version.ProjectID] = true
		}
	}
	if len(idSet) == 0 {
		return titles
	}
	ids := make([]string, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	encoded, err := json.Marshal(ids)
	if err != nil {
		return titles
	}
	var projects []modrinthProject
	if err := c.modrinthGet(ctx, "/v2/projects", url.Values{"ids": {string(encoded)}}, &projects); err != nil {
		return titles
	}
	for _, p := range projects {
		titles[p.ID] = p.Title
	}
	return titles
}

// checkCurseForgeUpdates 用 CurseForge 指纹匹配补充未被 Modrinth 匹配的模组。
func (c *Client) checkCurseForgeUpdates(ctx context.Context, files []LocalModFile, results []ModUpdate, matched map[int]bool, gameVersion, loader string) error {
	key, err := c.curseForgeKey(ctx)
	if err != nil {
		return nil //nolint:nilerr // 无 CurseForge 凭据时跳过补充匹配
	}
	fingerprints := make([]uint32, 0, len(files))
	for i, file := range files {
		if matched[i] {
			continue
		}
		value, convErr := strconv.ParseUint(strings.TrimSpace(file.Murmur2), 10, 32)
		if convErr == nil {
			fingerprints = append(fingerprints, uint32(value))
		}
	}
	if len(fingerprints) == 0 {
		return nil
	}
	var resp struct {
		Data struct {
			ExactMatches []struct {
				ID   int64     `json:"id"`
				File cfModFile `json:"file"`
			} `json:"exactMatches"`
		} `json:"data"`
	}
	body := map[string]any{"fingerprints": fingerprints}
	if err := c.curseForgeRequest(ctx, key, http.MethodPost, "/v1/fingerprints/432", nil, body, &resp); err != nil {
		return err
	}
	byFingerprint := make(map[string]int64, len(resp.Data.ExactMatches))
	for _, match := range resp.Data.ExactMatches {
		byFingerprint[strconv.FormatInt(match.File.FileFingerprint, 10)] = match.ID
	}
	for i, file := range files {
		if matched[i] || file.Murmur2 == "" {
			continue
		}
		projectID, ok := byFingerprint[file.Murmur2]
		if !ok {
			continue
		}
		pid := strconv.FormatInt(projectID, 10)
		installed := ""
		if cur, err := c.Files(ctx, CurseForge, pid, FileFilter{}); err == nil {
			for _, f := range cur {
				if f.Murmur2 == file.Murmur2 {
					installed = f.Version
					break
				}
			}
		}
		result := ModUpdate{FileName: file.FileName, Source: CurseForge, ProjectID: pid, InstalledVersion: installed}
		if project, err := c.Project(ctx, CurseForge, pid); err == nil {
			result.ProjectTitle = project.Title
		}
		var candidates []File
		filter := FileFilter{GameVersion: gameVersion}
		if loader != "" {
			filter.Loader = loader
		}
		if all, err := c.Files(ctx, CurseForge, pid, FileFilter{}); err == nil {
			candidates = FilterFiles(all, filter)
		}
		if len(candidates) > 0 {
			sort.SliceStable(candidates, func(a, b int) bool { return candidates[a].PublishedAt.After(candidates[b].PublishedAt) })
			latest := candidates[0]
			result.LatestVersion = latest.Version
			result.LatestFileID = latest.ID
			result.LatestURL = latest.URL
			result.LatestSHA1 = latest.SHA1
			result.LatestSize = latest.Size
			result.HasUpdate = latest.SHA1 != file.SHA1 && latest.Murmur2 != file.Murmur2
		}
		results[i] = result
	}
	return nil
}
