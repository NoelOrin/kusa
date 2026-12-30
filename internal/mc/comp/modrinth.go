package comp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var modrinthSortIndex = map[string]string{
	"relevance": "relevance",
	"downloads": "downloads",
	"follows":   "follows",
	"newest":    "newest",
	"updated":   "updated",
}

type modrinthSearchResponse struct {
	Hits      []modrinthHit `json:"hits"`
	Offset    int           `json:"offset"`
	Limit     int           `json:"limit"`
	TotalHits int           `json:"total_hits"`
}

type modrinthHit struct {
	ProjectID    string    `json:"project_id"`
	Slug         string    `json:"slug"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	Categories   []string  `json:"categories"`
	Downloads    int64     `json:"downloads"`
	IconURL      string    `json:"icon_url"`
	DateModified time.Time `json:"date_modified"`
	ProjectType  string    `json:"project_type"`
}

type modrinthProject struct {
	ID          string    `json:"id"`
	ProjectType string    `json:"project_type"`
	Slug        string    `json:"slug"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Categories  []string  `json:"categories"`
	Downloads   int64     `json:"downloads"`
	IconURL     string    `json:"icon_url"`
	Updated     time.Time `json:"updated"`
}

type modrinthVersion struct {
	ID            string                `json:"id"`
	ProjectID     string                `json:"project_id"`
	Name          string                `json:"name"`
	VersionNumber string                `json:"version_number"`
	VersionType   string                `json:"version_type"`
	DatePublished time.Time             `json:"date_published"`
	GameVersions  []string              `json:"game_versions"`
	Loaders       []string              `json:"loaders"`
	Files         []modrinthVersionFile `json:"files"`
	Dependencies  []modrinthDependency  `json:"dependencies"`
}

type modrinthVersionFile struct {
	URL      string            `json:"url"`
	Filename string            `json:"filename"`
	Primary  bool              `json:"primary"`
	Size     int64             `json:"size"`
	Hashes   map[string]string `json:"hashes"`
}

type modrinthDependency struct {
	VersionID      string `json:"version_id"`
	ProjectID      string `json:"project_id"`
	DependencyType string `json:"dependency_type"`
}

// modrinthGet 发出 Modrinth API GET 请求并解析 JSON。
func (c *Client) modrinthGet(ctx context.Context, path string, query url.Values, out any) error {
	raw := joinURL(c.api.ModrinthBaseURL, path)
	if len(query) > 0 {
		raw += "?" + query.Encode()
	}
	return c.api.doJSON(ctx, http.MethodGet, raw, nil, nil, out)
}

// searchModrinth 按统一查询条件检索 Modrinth 并写入项目缓存。
func (c *Client) searchModrinth(ctx context.Context, q Query) (SearchResult, error) {
	if q.ProjectType == World {
		return SearchResult{}, fmt.Errorf("comp: Modrinth 不支持世界存档检索，请使用 CurseForge: %w", ErrUnsupported)
	}
	index, ok := modrinthSortIndex[q.Sort]
	if !ok {
		return SearchResult{}, fmt.Errorf("comp: 不支持的排序方式 %q: %w", q.Sort, ErrInvalid)
	}
	// 每个条件组之间是 AND；categories 与 loader 都对应 Modrinth 的分类 facet。
	facets := make([][]string, 0, 2+len(q.Categories))
	if q.ProjectType != "" {
		facets = append(facets, []string{"project_type:" + string(q.ProjectType)})
	}
	if q.GameVersion != "" {
		facets = append(facets, []string{"versions:" + q.GameVersion})
	}
	if q.Loader != "" {
		facets = append(facets, []string{"categories:" + q.Loader})
	}
	for _, cat := range q.Categories {
		facets = append(facets, []string{"categories:" + cat})
	}
	encodedFacets, err := json.Marshal(facets)
	if err != nil {
		return SearchResult{}, fmt.Errorf("comp: 编码检索 facets 失败: %w", err)
	}
	params := url.Values{}
	if q.Search != "" {
		params.Set("query", q.Search)
	}
	if len(facets) > 0 {
		params.Set("facets", string(encodedFacets))
	}
	params.Set("index", index)
	params.Set("offset", strconv.Itoa((q.Page-1)*q.PageSize))
	params.Set("limit", strconv.Itoa(q.PageSize))

	var resp modrinthSearchResponse
	if err := c.modrinthGet(ctx, "/v2/search", params, &resp); err != nil {
		return SearchResult{}, err
	}
	projects := make([]Project, 0, len(resp.Hits))
	for _, hit := range resp.Hits {
		p := Project{
			Source:     Modrinth,
			ID:         hit.ProjectID,
			Type:       ProjectType(hit.ProjectType),
			Slug:       hit.Slug,
			Title:      hit.Title,
			Summary:    hit.Description,
			IconURL:    hit.IconURL,
			Categories: hit.Categories,
			Downloads:  hit.Downloads,
			UpdatedAt:  hit.DateModified,
		}
		if err := c.store.PutProject(ctx, p); err != nil {
			return SearchResult{}, fmt.Errorf("comp: 写入项目缓存失败: %w", err)
		}
		projects = append(projects, p)
	}
	return SearchResult{Projects: projects, Total: resp.TotalHits, Page: q.Page, Size: q.PageSize}, nil
}

// projectModrinth 拉取 Modrinth 项目详情。
func (c *Client) projectModrinth(ctx context.Context, id string) (Project, error) {
	var raw modrinthProject
	if err := c.modrinthGet(ctx, "/v2/projects/"+url.PathEscape(id), nil, &raw); err != nil {
		return Project{}, err
	}
	return Project{
		Source:     Modrinth,
		ID:         raw.ID,
		Type:       ProjectType(raw.ProjectType),
		Slug:       raw.Slug,
		Title:      raw.Title,
		Summary:    raw.Description,
		IconURL:    raw.IconURL,
		Categories: raw.Categories,
		Downloads:  raw.Downloads,
		UpdatedAt:  raw.Updated,
	}, nil
}

// filesModrinth 拉取 Modrinth 项目的全部版本文件，不应用过滤条件。
func (c *Client) filesModrinth(ctx context.Context, id string) ([]File, error) {
	var versions []modrinthVersion
	if err := c.modrinthGet(ctx, "/v2/project/"+url.PathEscape(id)+"/version", nil, &versions); err != nil {
		return nil, err
	}
	files := make([]File, 0, len(versions))
	for _, v := range versions {
		f, err := mapModrinthVersion(v)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

// modrinthVersion 按 version id 拉取单个版本文件。
func (c *Client) modrinthVersion(ctx context.Context, id string) (File, error) {
	var v modrinthVersion
	if err := c.modrinthGet(ctx, "/v2/versions/"+url.PathEscape(id), nil, &v); err != nil {
		return File{}, err
	}
	return mapModrinthVersion(v)
}

// mapModrinthVersion 将 Modrinth 版本映射为统一 File，优先取 primary 文件。
func mapModrinthVersion(v modrinthVersion) (File, error) {
	if len(v.Files) == 0 {
		return File{}, fmt.Errorf("comp: Modrinth 版本 %q 没有文件: %w", v.ID, ErrNotFound)
	}
	chosen := v.Files[0]
	for _, candidate := range v.Files {
		if candidate.Primary {
			chosen = candidate
			break
		}
	}
	releaseType, err := parseModrinthReleaseType(v.VersionType)
	if err != nil {
		return File{}, err
	}
	deps := make([]Dependency, 0, len(v.Dependencies))
	for _, raw := range v.Dependencies {
		depType, ok := modrinthDependencyType(raw.DependencyType)
		if !ok {
			return File{}, fmt.Errorf("comp: Modrinth 依赖类型 %q 未知: %w", raw.DependencyType, ErrInvalid)
		}
		deps = append(deps, Dependency{
			Source:    Modrinth,
			ProjectID: raw.ProjectID,
			FileID:    raw.VersionID,
			Type:      depType,
		})
	}
	return File{
		Source:       Modrinth,
		ID:           v.ID,
		Name:         chosen.Filename,
		Version:      v.VersionNumber,
		URL:          chosen.URL,
		SHA1:         chosen.Hashes["sha1"],
		SHA512:       chosen.Hashes["sha512"],
		Size:         chosen.Size,
		GameVersions: v.GameVersions,
		Loaders:      v.Loaders,
		ReleaseType:  releaseType,
		Dependencies: deps,
		PublishedAt:  v.DatePublished,
	}, nil
}

// parseModrinthReleaseType 将 Modrinth version_type 映射为发布类型。
func parseModrinthReleaseType(raw string) (ReleaseType, error) {
	switch strings.ToLower(raw) {
	case "release":
		return Release, nil
	case "beta":
		return Beta, nil
	case "alpha":
		return Alpha, nil
	}
	return 0, fmt.Errorf("comp: Modrinth 发布类型 %q 未知: %w", raw, ErrInvalid)
}

// modrinthDependencyType 将 Modrinth dependency_type 映射为统一依赖类型。
func modrinthDependencyType(raw string) (DependencyType, bool) {
	switch raw {
	case "required":
		return DepRequired, true
	case "optional":
		return DepOptional, true
	case "incompatible":
		return DepIncompatible, true
	case "embedded":
		return DepEmbedded, true
	}
	return "", false
}
