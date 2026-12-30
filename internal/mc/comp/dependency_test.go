package comp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func modrinthVersionJSON(id, projectID, filename, sha1 string, deps []map[string]any) map[string]any {
	if deps == nil {
		deps = []map[string]any{}
	}
	return map[string]any{
		"id": id, "project_id": projectID, "version_number": "1.0", "version_type": "release",
		"date_published": "2024-01-01T00:00:00Z",
		"game_versions":  []string{"1.20.1"}, "loaders": []string{"fabric"},
		"files": []map[string]any{{
			"url": "https://cdn.example/" + filename, "filename": filename, "primary": true,
			"size": 10, "hashes": map[string]string{"sha1": sha1, "sha512": sha1 + "512"},
		}},
		"dependencies": deps,
	}
}

func dependencyServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var optionalCalls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/versions/a-ver", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, modrinthVersionJSON("a-ver", "proj-a", "a.jar", "a-sha1", []map[string]any{
			{"project_id": "proj-b", "dependency_type": "required"},
			{"project_id": "proj-emb", "dependency_type": "embedded"},
		}))
	})
	mux.HandleFunc("/v2/project/proj-b/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, []map[string]any{
			modrinthVersionJSON("b-ver", "proj-b", "b.jar", "b-sha1", nil),
		})
	})
	mux.HandleFunc("/v2/versions/opt-ver", func(w http.ResponseWriter, r *http.Request) {
		optionalCalls.Add(1)
		writeJSON(t, w, http.StatusOK, modrinthVersionJSON("opt-ver", "proj-opt", "opt.jar", "opt-sha1", nil))
	})
	mux.HandleFunc("/v2/versions/inc-ver", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, modrinthVersionJSON("inc-ver", "proj-inc", "inc.jar", "inc-sha1", nil))
	})
	mux.HandleFunc("/v2/versions/cyc-a", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, modrinthVersionJSON("cyc-a", "proj-cyc-a", "ca.jar", "ca-sha1", []map[string]any{
			{"project_id": "proj-cyc-b", "version_id": "cyc-b", "dependency_type": "required"},
		}))
	})
	mux.HandleFunc("/v2/versions/cyc-b", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, modrinthVersionJSON("cyc-b", "proj-cyc-b", "cb.jar", "cb-sha1", []map[string]any{
			{"project_id": "proj-cyc-a", "version_id": "cyc-a", "dependency_type": "required"},
		}))
	})
	mux.HandleFunc("/v2/versions/self-ver", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, modrinthVersionJSON("self-ver", "proj-self", "self.jar", "self-sha1", []map[string]any{
			{"project_id": "proj-self", "version_id": "self-ver", "dependency_type": "required"},
		}))
	})
	mux.HandleFunc("/v2/versions/missing", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("不应请求 %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &optionalCalls
}

func depRoot() File {
	return File{
		ID: "root-ver", Name: "root.jar", Version: "1.0",
		URL: "https://cdn.example/root.jar", SHA1: "root-sha1", Size: 10, ReleaseType: Release,
		Dependencies: []Dependency{
			{Source: Modrinth, ProjectID: "proj-a", FileID: "a-ver", Type: DepRequired},
			{Source: Modrinth, ProjectID: "proj-opt", FileID: "opt-ver", Type: DepOptional},
			{Source: Modrinth, ProjectID: "proj-emb", Type: DepEmbedded},
			{Source: Modrinth, ProjectID: "proj-inc", FileID: "inc-ver", Type: DepIncompatible},
		},
	}
}

func TestResolveDependenciesRequiredOptionalAndInstalled(t *testing.T) {
	ctx := context.Background()
	srv, optionalCalls := dependencyServer(t)
	c := newTestClient(t, srv.URL, srv.URL, nil, NewCacheStore(t.TempDir()), nil)

	plan, err := c.ResolveDependencies(ctx, depRoot(), DepOptions{
		GameVersion: "1.20.1", Loader: "fabric",
		Installed: []File{{ID: "b-ver", SHA1: "b-sha1"}},
	})
	if err != nil {
		t.Fatalf("ResolveDependencies() 出错: %v", err)
	}
	if len(plan.Files) != 2 {
		t.Fatalf("Files 条数 = %d，期望 2（root + a，b 已安装去重）: %+v", len(plan.Files), plan.Files)
	}
	if plan.Files[0].ID != "root-ver" || plan.Files[1].ID != "a-ver" {
		t.Errorf("Files 顺序/内容不符: %+v", plan.Files)
	}
	if len(plan.Tasks) != len(plan.Files) {
		t.Fatalf("Tasks 条数 = %d，期望 %d", len(plan.Tasks), len(plan.Files))
	}
	if plan.Tasks[1].SHA1 != "a-sha1" || plan.Tasks[1].Size != 10 || len(plan.Tasks[1].Sources) == 0 {
		t.Errorf("Task 字段不符: %+v", plan.Tasks[1])
	}
	if len(plan.Warnings) != 1 || plan.Warnings[0].Code != WarningOptionalSkipped {
		t.Errorf("Warnings = %+v，期望一条可选依赖跳过警告", plan.Warnings)
	}
	if optionalCalls.Load() != 0 {
		t.Errorf("未包含可选依赖时不应请求其文件")
	}

	plan2, err := c.ResolveDependencies(ctx, depRoot(), DepOptions{
		GameVersion: "1.20.1", Loader: "fabric", IncludeOptional: true,
	})
	if err != nil {
		t.Fatalf("IncludeOptional ResolveDependencies() 出错: %v", err)
	}
	if len(plan2.Files) != 4 {
		t.Fatalf("IncludeOptional Files 条数 = %d，期望 4: %+v", len(plan2.Files), plan2.Files)
	}
	if len(plan2.Warnings) != 0 {
		t.Errorf("IncludeOptional Warnings = %+v，期望空", plan2.Warnings)
	}
	if optionalCalls.Load() != 1 {
		t.Errorf("IncludeOptional 应请求可选依赖文件一次")
	}
}

func TestResolveDependenciesIncompatibleInstalled(t *testing.T) {
	ctx := context.Background()
	srv, _ := dependencyServer(t)
	c := newTestClient(t, srv.URL, srv.URL, nil, NewCacheStore(t.TempDir()), nil)

	// 不兼容依赖未安装：忽略且不进入计划。
	plan, err := c.ResolveDependencies(ctx, depRoot(), DepOptions{GameVersion: "1.20.1", Loader: "fabric"})
	if err != nil {
		t.Fatalf("不兼容依赖未安装时不应报错: %v", err)
	}
	for _, f := range plan.Files {
		if f.ID == "inc-ver" {
			t.Error("不兼容依赖不应进入计划")
		}
	}

	// 不兼容依赖已安装（按哈希命中）应报错。
	_, err = c.ResolveDependencies(ctx, depRoot(), DepOptions{
		GameVersion: "1.20.1", Loader: "fabric",
		Installed: []File{{ID: "other", SHA1: "inc-sha1"}},
	})
	if err == nil {
		t.Fatal("不兼容依赖已安装应报错")
	}
}

func TestResolveDependenciesCycle(t *testing.T) {
	ctx := context.Background()
	srv, _ := dependencyServer(t)
	c := newTestClient(t, srv.URL, srv.URL, nil, NewCacheStore(t.TempDir()), nil)
	root := File{
		ID: "cyc-root", Name: "root.jar", URL: "https://cdn.example/root.jar", Size: 1, ReleaseType: Release,
		Dependencies: []Dependency{{Source: Modrinth, ProjectID: "proj-cyc-a", FileID: "cyc-a", Type: DepRequired}},
	}
	if _, err := c.ResolveDependencies(ctx, root, DepOptions{}); !errors.Is(err, ErrDependencyCycle) {
		t.Errorf("环依赖错误 = %v，期望 ErrDependencyCycle", err)
	}
	self := File{
		ID: "self-ver", Name: "self.jar", URL: "https://cdn.example/self.jar", Size: 1, ReleaseType: Release,
		Dependencies: []Dependency{{Source: Modrinth, ProjectID: "proj-self", FileID: "self-ver", Type: DepRequired}},
	}
	if _, err := c.ResolveDependencies(ctx, self, DepOptions{}); !errors.Is(err, ErrDependencyCycle) {
		t.Errorf("自依赖错误 = %v，期望 ErrDependencyCycle", err)
	}
}

func TestResolveDependenciesMissingDependency(t *testing.T) {
	ctx := context.Background()
	srv, _ := dependencyServer(t)
	c := newTestClient(t, srv.URL, srv.URL, nil, NewCacheStore(t.TempDir()), nil)
	root := File{
		ID: "root", Name: "root.jar", URL: "https://cdn.example/root.jar", Size: 1, ReleaseType: Release,
		Dependencies: []Dependency{{Source: Modrinth, ProjectID: "proj-x", FileID: "missing", Type: DepRequired}},
	}
	if _, err := c.ResolveDependencies(ctx, root, DepOptions{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("缺失依赖错误 = %v，期望 ErrNotFound", err)
	}
}

func TestResolveDependenciesCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := newTestClient(t, "http://127.0.0.1:1", "http://127.0.0.1:1", nil, NewCacheStore(t.TempDir()), nil)
	if _, err := c.ResolveDependencies(ctx, depRoot(), DepOptions{}); !errors.Is(err, context.Canceled) {
		t.Errorf("取消错误 = %v，期望 context.Canceled", err)
	}
}
