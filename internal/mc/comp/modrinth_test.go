package comp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestModrinthSearchProjectAndFiles(t *testing.T) {
	ctx := context.Background()
	st := NewCacheStore(t.TempDir())
	var searchCalls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/search", func(w http.ResponseWriter, r *http.Request) {
		searchCalls.Add(1)
		q := r.URL.Query()
		wantFacets := "[[" + "\"project_type:mod\"" + "],[" + "\"versions:1.20.1\"" + "],[" + "\"categories:fabric\"" + "],[" + "\"categories:optimization\"" + "]]"
		if got := q.Get("facets"); got != wantFacets {
			t.Errorf("facets = %s，期望 %s", got, wantFacets)
		}
		if q.Get("query") != "lithium" || q.Get("index") != "downloads" || q.Get("offset") != "10" || q.Get("limit") != "10" {
			t.Errorf("查询参数不符: %v", q)
		}
		if q.Get("User-Agent") != "" {
			t.Errorf("User-Agent 不应出现在 query")
		}
		if r.Header.Get("User-Agent") != "kusa" {
			t.Errorf("User-Agent = %q，期望 kusa", r.Header.Get("User-Agent"))
		}
		writeJSON(t, w, http.StatusOK, map[string]any{
			"hits": []map[string]any{{
				"project_id":    "AANobbMI",
				"slug":          "sodium",
				"title":         "Sodium",
				"description":   "渲染优化",
				"categories":    []string{"optimization"},
				"downloads":     100,
				"icon_url":      "https://cdn.example/icon.png",
				"date_modified": "2024-01-02T03:04:05Z",
				"project_type":  "mod",
			}},
			"offset":     10,
			"limit":      10,
			"total_hits": 42,
		})
	})
	mux.HandleFunc("/v2/projects/AANobbMI", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{
			"id":           "AANobbMI",
			"slug":         "sodium",
			"title":        "Sodium",
			"description":  "渲染优化",
			"categories":   []string{"optimization"},
			"downloads":    100,
			"icon_url":     "https://cdn.example/icon.png",
			"updated":      "2024-01-02T03:04:05Z",
			"project_type": "mod",
		})
	})
	mux.HandleFunc("/v2/project/AANobbMI/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, []map[string]any{{
			"id":             "ver-1",
			"project_id":     "AANobbMI",
			"name":           "Sodium 0.5",
			"version_number": "0.5.0",
			"version_type":   "release",
			"date_published": "2024-01-01T00:00:00Z",
			"game_versions":  []string{"1.20.1"},
			"loaders":        []string{"fabric"},
			"files": []map[string]any{{
				"url":      "https://cdn.example/sodium.jar",
				"filename": "sodium-0.5.jar",
				"primary":  true,
				"size":     123,
				"hashes":   map[string]string{"sha1": "aa", "sha512": "bb"},
			}},
			"dependencies": []map[string]any{{
				"project_id":      "proj-dep",
				"version_id":      "ver-dep",
				"dependency_type": "required",
			}},
		}, {
			"id":             "ver-beta",
			"project_id":     "AANobbMI",
			"version_number": "0.4.0",
			"version_type":   "beta",
			"date_published": "2023-12-01T00:00:00Z",
			"game_versions":  []string{"1.20.1"},
			"loaders":        []string{"fabric"},
			"files": []map[string]any{{
				"url": "https://cdn.example/sodium-beta.jar", "filename": "sodium-0.4.jar", "size": 1,
			}},
		}})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := newTestClient(t, srv.URL, srv.URL, nil, st, nil)
	res, err := c.Search(ctx, Query{
		Source: Modrinth, Search: "lithium", ProjectType: Mod,
		GameVersion: "1.20.1", Loader: "Fabric", Categories: []string{"optimization"},
		Sort: "downloads", Page: 2, PageSize: 10,
	})
	if err != nil {
		t.Fatalf("Search() 出错: %v", err)
	}
	if res.Total != 42 || res.Page != 2 || res.Size != 10 || len(res.Projects) != 1 {
		t.Fatalf("SearchResult = %+v", res)
	}
	p := res.Projects[0]
	if p.Source != Modrinth || p.ID != "AANobbMI" || p.Slug != "sodium" || p.Title != "Sodium" || p.Summary != "渲染优化" || p.Downloads != 100 {
		t.Errorf("Project 映射不符: %+v", p)
	}
	if !p.UpdatedAt.Equal(time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Errorf("UpdatedAt = %v", p.UpdatedAt)
	}
	if _, ok, err := st.GetProject(ctx, Modrinth, "AANobbMI"); err != nil || !ok {
		t.Errorf("搜索结果应写入缓存: ok=%v err=%v", ok, err)
	}

	got, err := c.Project(ctx, Modrinth, "AANobbMI")
	if err != nil {
		t.Fatalf("Project() 出错: %v", err)
	}
	if got.ID != "AANobbMI" || got.Slug != "sodium" {
		t.Errorf("Project() = %+v", got)
	}
	if _, err := c.Project(ctx, Modrinth, "AANobbMI"); err != nil {
		t.Fatalf("二次 Project() 出错: %v", err)
	}

	files, err := c.Files(ctx, Modrinth, "AANobbMI", FileFilter{GameVersion: "1.20.1", Loader: "fabric", ReleaseType: Release})
	if err != nil {
		t.Fatalf("Files() 出错: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("Files() 返回 %d 条，期望 1 条: %+v", len(files), files)
	}
	f := files[0]
	if f.ID != "ver-1" || f.Name != "sodium-0.5.jar" || f.Version != "0.5.0" || f.URL != "https://cdn.example/sodium.jar" {
		t.Errorf("File 映射不符: %+v", f)
	}
	if f.SHA1 != "aa" || f.SHA512 != "bb" || f.Size != 123 || f.ReleaseType != Release {
		t.Errorf("File 校验字段不符: %+v", f)
	}
	if len(f.Dependencies) != 1 || f.Dependencies[0] != (Dependency{Source: Modrinth, ProjectID: "proj-dep", FileID: "ver-dep", Type: DepRequired}) {
		t.Errorf("依赖映射不符: %+v", f.Dependencies)
	}
	if !f.PublishedAt.Equal(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("PublishedAt = %v", f.PublishedAt)
	}
}

func TestModrinthNotFoundAndRateLimit(t *testing.T) {
	ctx := context.Background()
	st := NewCacheStore(t.TempDir())
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/projects/missing":
			http.NotFound(w, r)
		case "/v2/projects/retry":
			if calls.Add(1) < 3 {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			writeJSON(t, w, http.StatusOK, map[string]any{
				"id": "retry", "slug": "retry", "title": "Retry", "updated": "2024-01-01T00:00:00Z", "project_type": "mod",
			})
		case "/v2/projects/limited":
			calls.Add(1)
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, srv.URL, nil, st, nil)
	if _, err := c.Project(ctx, Modrinth, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("404 错误 = %v，期望 ErrNotFound", err)
	}
	if _, err := c.Project(ctx, Modrinth, "retry"); err != nil {
		t.Errorf("429 重试后应成功: %v", err)
	}
	c.api.MaxAttempts = 2
	calls.Store(0)
	if _, err := c.Project(ctx, Modrinth, "limited"); !errors.Is(err, ErrRateLimited) {
		t.Errorf("持续 429 错误 = %v，期望 ErrRateLimited", err)
	}
	if calls.Load() != 2 {
		t.Errorf("持续 429 调用次数 = %d，期望 2", calls.Load())
	}
}

func TestModrinthInvalidQuery(t *testing.T) {
	c := &Client{api: NewAPIClient(0)}
	ctx := context.Background()
	if _, err := c.Search(ctx, Query{Source: Source("bogus")}); !errors.Is(err, ErrInvalid) {
		t.Errorf("未知 Source 错误 = %v，期望 ErrInvalid", err)
	}
	if _, err := c.Search(ctx, Query{Source: Modrinth, Page: -1}); !errors.Is(err, ErrInvalid) {
		t.Errorf("负页码错误 = %v，期望 ErrInvalid", err)
	}
	if _, err := c.Search(ctx, Query{Source: CurseForge, Sort: "bogus"}); err == nil {
		t.Error("未知排序应报错")
	}
}

func TestModrinthDataPackSearchFacetsAndWorldUnsupported(t *testing.T) {
	ctx := context.Background()
	st := NewCacheStore(t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/search" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		wantFacets := "[[\"project_type:datapack\"],[\"versions:1.21\"],[\"categories:datapack\"]]"
		if got := q.Get("facets"); got != wantFacets {
			t.Errorf("facets = %s，期望 %s", got, wantFacets)
		}
		writeJSON(t, w, http.StatusOK, map[string]any{
			"hits": []map[string]any{{
				"project_id": "datapack-1", "slug": "veinmining", "title": "Veinmining",
				"description": "数据包", "categories": []string{"datapack"}, "downloads": 5,
				"date_modified": "2024-01-02T03:04:05Z", "project_type": "datapack",
			}},
			"offset": 0, "limit": 20, "total_hits": 1,
		})
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, srv.URL, nil, st, nil)
	res, err := c.Search(ctx, Query{
		Source: Modrinth, ProjectType: DataPack, GameVersion: "1.21", Loader: "datapack",
	})
	if err != nil {
		t.Fatalf("数据包搜索出错: %v", err)
	}
	if len(res.Projects) != 1 || res.Projects[0].ID != "datapack-1" || res.Total != 1 {
		t.Fatalf("数据包搜索结果不符: %+v", res)
	}
	if _, err := c.Search(ctx, Query{Source: Modrinth, ProjectType: World}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Modrinth 世界搜索错误 = %v，期望 ErrUnsupported", err)
	}
}
