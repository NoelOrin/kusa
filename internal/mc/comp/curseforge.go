package comp

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	curseForgeGameID       = 432
	curseForgePageSize     = 50
	SecretCurseForgeAPIKey = "curseforge_api_key"
)

var curseForgeClassID = map[ProjectType]int{
	Mod:          6,
	Modpack:      4471,
	ResourcePack: 12,
	Shader:       6552,
	DataPack:     6945,
	World:        17,
}

var curseForgeLoaderID = map[string]int{
	"forge":    1,
	"fabric":   4,
	"quilt":    5,
	"neoforge": 6,
}

var curseForgeSortField = map[string]int{
	"relevance": 2,
	"downloads": 6,
	"updated":   3,
	"newest":    3,
}

type cfPagination struct {
	Index       int `json:"index"`
	PageSize    int `json:"pageSize"`
	ResultCount int `json:"resultCount"`
	TotalCount  int `json:"totalCount"`
}

type cfCategory struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type cfLogo struct {
	URL          string `json:"url"`
	ThumbnailURL string `json:"thumbnailUrl"`
}

type cfMod struct {
	ID            int64        `json:"id"`
	GameID        int          `json:"gameId"`
	Name          string       `json:"name"`
	Slug          string       `json:"slug"`
	Summary       string       `json:"summary"`
	DownloadCount int64        `json:"downloadCount"`
	ClassID       int          `json:"classId"`
	Categories    []cfCategory `json:"categories"`
	Logo          cfLogo       `json:"logo"`
	DateModified  time.Time    `json:"dateModified"`
}

type cfModFile struct {
	ID              int64          `json:"id"`
	ModID           int64          `json:"modId"`
	DisplayName     string         `json:"displayName"`
	FileName        string         `json:"fileName"`
	ReleaseType     int            `json:"releaseType"`
	FileDate        time.Time      `json:"fileDate"`
	FileLength      int64          `json:"fileLength"`
	DownloadURL     string         `json:"downloadUrl"`
	FileFingerprint int64          `json:"fileFingerprint"`
	Hashes          []cfFileHash   `json:"hashes"`
	GameVersions    []string       `json:"gameVersions"`
	Dependencies    []cfDependency `json:"dependencies"`
}

type cfFileHash struct {
	Value string `json:"value"`
	Algo  int    `json:"algo"`
}

type cfDependency struct {
	ModID        int64 `json:"modId"`
	FileID       int64 `json:"fileId"`
	RelationType int   `json:"relationType"`
}

type cfSearchResponse struct {
	Data       []cfMod      `json:"data"`
	Pagination cfPagination `json:"pagination"`
}

// curseForgeKey 读取 CurseForge API key；缺失时明确返回 ErrAPIKeyMissing。
func (c *Client) curseForgeKey(ctx context.Context) (string, error) {
	if c.keys == nil {
		return "", ErrAPIKeyMissing
	}
	key, err := c.keys.CurseForgeAPIKey(ctx)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(key) == "" {
		return "", ErrAPIKeyMissing
	}
	return key, nil
}

// curseForgeRequest 发出携带 x-api-key 的 CurseForge 请求。
func (c *Client) curseForgeRequest(ctx context.Context, key, method, path string, query url.Values, body, out any) error {
	raw := joinURL(c.api.CurseForgeBaseURL, path)
	if len(query) > 0 {
		raw += "?" + query.Encode()
	}
	return c.api.doJSON(ctx, method, raw, map[string]string{"x-api-key": key}, body, out)
}

// searchCurseForge 按统一查询条件检索 CurseForge 并写入项目缓存。
func (c *Client) searchCurseForge(ctx context.Context, q Query) (SearchResult, error) {
	sortField, ok := curseForgeSortField[q.Sort]
	if !ok {
		return SearchResult{}, fmt.Errorf("comp: 不支持的排序方式 %q: %w", q.Sort, ErrInvalid)
	}
	classID := 0
	if q.ProjectType != "" {
		classID, ok = curseForgeClassID[q.ProjectType]
		if !ok {
			return SearchResult{}, fmt.Errorf("comp: 不支持的资源类型 %q: %w", q.ProjectType, ErrInvalid)
		}
	}
	loaderID := 0
	if q.Loader != "" {
		loaderID, ok = curseForgeLoaderID[strings.ToLower(q.Loader)]
		if !ok {
			return SearchResult{}, fmt.Errorf("comp: CurseForge 不支持的加载器 %q: %w", q.Loader, ErrInvalid)
		}
	}
	key, err := c.curseForgeKey(ctx)
	if err != nil {
		return SearchResult{}, err
	}
	params := url.Values{}
	params.Set("gameId", strconv.Itoa(curseForgeGameID))
	if classID > 0 {
		params.Set("classId", strconv.Itoa(classID))
	}
	if q.Search != "" {
		params.Set("searchFilter", q.Search)
	}
	if q.GameVersion != "" {
		params.Set("gameVersion", q.GameVersion)
	}
	if loaderID > 0 {
		params.Set("modLoaderType", strconv.Itoa(loaderID))
	}
	params.Set("sortField", strconv.Itoa(sortField))
	params.Set("sortOrder", "desc")
	params.Set("index", strconv.Itoa((q.Page-1)*q.PageSize))
	params.Set("pageSize", strconv.Itoa(q.PageSize))

	var resp cfSearchResponse
	if err := c.curseForgeRequest(ctx, key, http.MethodGet, "/v1/mods/search", params, nil, &resp); err != nil {
		return SearchResult{}, err
	}
	projects := make([]Project, 0, len(resp.Data))
	for _, raw := range resp.Data {
		p := mapCurseForgeProject(raw)
		if !matchesCategories(p.Categories, q.Categories) {
			continue
		}
		if err := c.store.PutProject(ctx, p); err != nil {
			return SearchResult{}, fmt.Errorf("comp: 写入项目缓存失败: %w", err)
		}
		projects = append(projects, p)
	}
	return SearchResult{Projects: projects, Total: resp.Pagination.TotalCount, Page: q.Page, Size: q.PageSize}, nil
}

// matchesCategories 判断项目分类名是否包含全部要求的分类（大小写不敏感）。
func matchesCategories(have, want []string) bool {
	for _, w := range want {
		if !containsFold(have, w) {
			return false
		}
	}
	return true
}

// projectCurseForge 拉取 CurseForge 项目详情。
func (c *Client) projectCurseForge(ctx context.Context, id string) (Project, error) {
	key, err := c.curseForgeKey(ctx)
	if err != nil {
		return Project{}, err
	}
	var resp struct {
		Data cfMod `json:"data"`
	}
	if err := c.curseForgeRequest(ctx, key, http.MethodGet, "/v1/mods/"+url.PathEscape(id), nil, nil, &resp); err != nil {
		return Project{}, err
	}
	return mapCurseForgeProject(resp.Data), nil
}

// filesCurseForge 分页拉取 CurseForge 项目的完整文件列表，并补齐空 downloadUrl 的下载地址。
// 返回的列表不应用过滤条件，由调用方在缓存之后统一过滤。
func (c *Client) filesCurseForge(ctx context.Context, id string) ([]File, error) {
	key, err := c.curseForgeKey(ctx)
	if err != nil {
		return nil, err
	}
	var all []File
	for index := 0; ; index += curseForgePageSize {
		params := url.Values{}
		params.Set("index", strconv.Itoa(index))
		params.Set("pageSize", strconv.Itoa(curseForgePageSize))
		var resp struct {
			Data       []cfModFile  `json:"data"`
			Pagination cfPagination `json:"pagination"`
		}
		if err := c.curseForgeRequest(ctx, key, http.MethodGet, "/v1/mods/"+url.PathEscape(id)+"/files", params, nil, &resp); err != nil {
			return nil, err
		}
		if len(resp.Data) == 0 {
			break
		}
		files, err := c.mapCurseForgeFiles(ctx, key, id, resp.Data)
		if err != nil {
			return nil, err
		}
		all = append(all, files...)
		if resp.Pagination.TotalCount == 0 || len(all) >= resp.Pagination.TotalCount {
			break
		}
	}
	return all, nil
}

// curseForgeFileByID 通过 POST /v1/mods/files 按文件 id 取单个文件。
func (c *Client) curseForgeFileByID(ctx context.Context, fileID string) (File, error) {
	key, err := c.curseForgeKey(ctx)
	if err != nil {
		return File{}, err
	}
	numericID, err := strconv.ParseInt(fileID, 10, 64)
	if err != nil {
		return File{}, fmt.Errorf("comp: CurseForge 文件 id %q 非法: %w", fileID, ErrInvalid)
	}
	var resp struct {
		Data []cfModFile `json:"data"`
	}
	body := map[string]any{"fileIds": []int64{numericID}}
	if err := c.curseForgeRequest(ctx, key, http.MethodPost, "/v1/mods/files", nil, body, &resp); err != nil {
		return File{}, err
	}
	for _, raw := range resp.Data {
		if strconv.FormatInt(raw.ID, 10) == fileID {
			files, err := c.mapCurseForgeFiles(ctx, key, strconv.FormatInt(raw.ModID, 10), []cfModFile{raw})
			if err != nil {
				return File{}, err
			}
			return files[0], nil
		}
	}
	return File{}, fmt.Errorf("comp: CurseForge 文件 %q 不存在: %w", fileID, ErrNotFound)
}

// mapCurseForgeFiles 映射文件列表，并为缺少 downloadUrl 的文件查询 download-url 端点。
func (c *Client) mapCurseForgeFiles(ctx context.Context, key, projectID string, rawFiles []cfModFile) ([]File, error) {
	files := make([]File, 0, len(rawFiles))
	for _, raw := range rawFiles {
		file, err := mapCurseForgeFile(raw)
		if err != nil {
			return nil, err
		}
		if file.URL == "" {
			modID := projectID
			if raw.ModID > 0 {
				modID = strconv.FormatInt(raw.ModID, 10)
			}
			downloadURL, err := c.curseForgeDownloadURL(ctx, key, modID, strconv.FormatInt(raw.ID, 10))
			if err != nil {
				return nil, err
			}
			file.URL = downloadURL
		}
		files = append(files, file)
	}
	return files, nil
}

// curseForgeDownloadURL 查询 CurseForge 文件的下载地址。
func (c *Client) curseForgeDownloadURL(ctx context.Context, key, modID, fileID string) (string, error) {
	var resp struct {
		Data string `json:"data"`
	}
	path := "/v1/mods/" + url.PathEscape(modID) + "/files/" + url.PathEscape(fileID) + "/download-url"
	if err := c.curseForgeRequest(ctx, key, http.MethodGet, path, nil, nil, &resp); err != nil {
		return "", err
	}
	if resp.Data == "" {
		return "", fmt.Errorf("comp: CurseForge 文件 %s 没有下载地址: %w", fileID, ErrNotFound)
	}
	return resp.Data, nil
}

// mapCurseForgeProject 将 CurseForge 项目映射为统一 Project。
func mapCurseForgeProject(raw cfMod) Project {
	categories := make([]string, 0, len(raw.Categories))
	for _, cat := range raw.Categories {
		categories = append(categories, cat.Name)
	}
	icon := raw.Logo.ThumbnailURL
	if icon == "" {
		icon = raw.Logo.URL
	}
	projectType := ProjectType("")
	for typ, classID := range curseForgeClassID {
		if classID == raw.ClassID {
			projectType = typ
			break
		}
	}
	return Project{
		Source:     CurseForge,
		ID:         strconv.FormatInt(raw.ID, 10),
		Type:       projectType,
		Slug:       raw.Slug,
		Title:      raw.Name,
		Summary:    raw.Summary,
		IconURL:    icon,
		Categories: categories,
		Downloads:  raw.DownloadCount,
		UpdatedAt:  raw.DateModified,
	}
}

// mapCurseForgeFile 将 CurseForge 文件映射为统一 File。
func mapCurseForgeFile(raw cfModFile) (File, error) {
	releaseType, err := curseForgeReleaseType(raw.ReleaseType)
	if err != nil {
		return File{}, err
	}
	var sha1 string
	for _, hash := range raw.Hashes {
		if hash.Algo == 1 {
			sha1 = hash.Value
		}
	}
	loaders := make([]string, 0, 2)
	for _, gv := range raw.GameVersions {
		if _, ok := curseForgeLoaderID[strings.ToLower(gv)]; ok {
			loaders = append(loaders, strings.ToLower(gv))
		}
	}
	deps := make([]Dependency, 0, len(raw.Dependencies))
	for _, dep := range raw.Dependencies {
		depType, ok, err := curseForgeDependencyType(dep.RelationType)
		if err != nil {
			return File{}, err
		}
		if !ok {
			continue
		}
		d := Dependency{
			Source:    CurseForge,
			ProjectID: strconv.FormatInt(dep.ModID, 10),
			Type:      depType,
		}
		if dep.FileID > 0 {
			d.FileID = strconv.FormatInt(dep.FileID, 10)
		}
		deps = append(deps, d)
	}
	murmur2 := ""
	if raw.FileFingerprint > 0 {
		murmur2 = strconv.FormatInt(raw.FileFingerprint, 10)
	}
	return File{
		Source:       CurseForge,
		ID:           strconv.FormatInt(raw.ID, 10),
		Name:         raw.FileName,
		Version:      raw.DisplayName,
		URL:          raw.DownloadURL,
		SHA1:         sha1,
		Murmur2:      murmur2,
		Size:         raw.FileLength,
		GameVersions: raw.GameVersions,
		Loaders:      loaders,
		ReleaseType:  releaseType,
		Dependencies: deps,
		PublishedAt:  raw.FileDate,
	}, nil
}

// curseForgeReleaseType 将 CurseForge releaseType 映射为发布类型。
func curseForgeReleaseType(raw int) (ReleaseType, error) {
	switch ReleaseType(raw) {
	case Release:
		return Release, nil
	case Beta:
		return Beta, nil
	case Alpha:
		return Alpha, nil
	}
	return 0, fmt.Errorf("comp: CurseForge 发布类型 %d 未知: %w", raw, ErrInvalid)
}

// curseForgeDependencyType 将 CurseForge relationType 映射为统一依赖类型。
// 1=EmbeddedLibrary，2=OptionalDependency，3=RequiredDependency，5=Incompatible；
// 4=Tool 与 6=Include 不属于 mod 依赖，返回 ok=false 忽略。
func curseForgeDependencyType(raw int) (DependencyType, bool, error) {
	switch raw {
	case 1:
		return DepEmbedded, true, nil
	case 2:
		return DepOptional, true, nil
	case 3:
		return DepRequired, true, nil
	case 4, 6:
		return "", false, nil
	case 5:
		return DepIncompatible, true, nil
	}
	return "", false, fmt.Errorf("comp: CurseForge 依赖关系类型 %d 未知: %w", raw, ErrInvalid)
}
