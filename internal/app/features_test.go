package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/mc/comp"
	"github.com/NoelOrin/kusa/internal/ui"
)

func TestCmdSearchCompForwardsSortAndPaging(t *testing.T) {
	var gotQuery map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/search" {
			http.NotFound(w, r)
			return
		}
		gotQuery = map[string]string{}
		for _, key := range []string{"query", "offset", "limit", "index", "facets"} {
			gotQuery[key] = r.URL.Query().Get(key)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"hits": []map[string]any{{
				"project_id": "dp-1", "slug": "veinmining", "title": "Veinmining",
				"description": "数据包", "categories": []string{"datapack"},
				"downloads": 7, "date_modified": "2024-01-02T03:04:05Z", "project_type": "datapack",
			}},
			"offset": 20, "limit": 10, "total_hits": 42,
		})
	}))
	defer srv.Close()

	api := comp.NewAPIClient(time.Second)
	api.ModrinthBaseURL = srv.URL
	api.MaxAttempts = 1
	client, err := comp.New(comp.Options{
		Config: config.Default(), Store: comp.NewCacheStore(t.TempDir()), API: api,
	})
	if err != nil {
		t.Fatalf("构造 comp 客户端: %v", err)
	}
	a := &App{comp: client}
	views, total, err := a.cmdSearchComp(context.Background(), ui.CompQuery{
		Source: "modrinth", ProjectType: "datapack", Search: "vein",
		GameVersion: "1.21", Loader: "datapack", Sort: "downloads", Page: 3, PageSize: 10,
	})
	if err != nil {
		t.Fatalf("cmdSearchComp: %v", err)
	}
	if total != 42 || len(views) != 1 || views[0].ID != "dp-1" {
		t.Fatalf("搜索结果 = total %d views %+v", total, views)
	}
	if gotQuery["query"] != "vein" || gotQuery["offset"] != "20" || gotQuery["limit"] != "10" ||
		gotQuery["index"] != "downloads" {
		t.Fatalf("检索参数未透传: %+v", gotQuery)
	}
	if gotQuery["facets"] != "[[\"project_type:datapack\"],[\"versions:1.21\"],[\"categories:datapack\"]]" {
		t.Fatalf("facets = %s", gotQuery["facets"])
	}
}
