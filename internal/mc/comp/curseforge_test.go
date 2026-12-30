package comp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/NoelOrin/kusa/internal/store"
)

type xorProtector struct{ key byte }

func (x xorProtector) Protect(plaintext []byte) ([]byte, error) {
	out := append([]byte("KUSA"), plaintext...)
	for i := range out {
		out[i] ^= x.key
	}
	return out, nil
}

func (x xorProtector) Unprotect(ciphertext []byte) ([]byte, error) {
	out := append([]byte(nil), ciphertext...)
	for i := range out {
		out[i] ^= x.key
	}
	if len(out) < 4 || string(out[:4]) != "KUSA" {
		return nil, errors.New("bad magic")
	}
	return out[4:], nil
}

func TestCurseForgeSearchProjectFilesAndDownloadURL(t *testing.T) {
	ctx := context.Background()
	st := NewCacheStore(t.TempDir())
	keys := &fakeKeys{key: "cf-secret"}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/mods/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("gameId") != "432" || q.Get("classId") != "6" || q.Get("gameVersion") != "1.20.1" ||
			q.Get("modLoaderType") != "4" || q.Get("searchFilter") != "jei" || q.Get("sortField") != "6" ||
			q.Get("sortOrder") != "desc" || q.Get("index") != "0" || q.Get("pageSize") != "10" {
			t.Errorf("搜索查询参数不符: %v", q)
		}
		writeJSON(t, w, http.StatusOK, map[string]any{
			"data": []map[string]any{{
				"id": 238222, "gameId": 432, "name": "Just Enough Items", "slug": "jei",
				"summary": "物品配方", "downloadCount": 500, "classId": 6,
				"categories":   []map[string]any{{"id": 1, "name": "API"}},
				"logo":         map[string]any{"thumbnailUrl": "https://cdn.example/logo.png"},
				"dateModified": "2024-01-02T03:04:05Z",
			}},
			"pagination": map[string]any{"index": 0, "pageSize": 10, "resultCount": 1, "totalCount": 1},
		})
	})
	modJSON := map[string]any{
		"id": 238222, "gameId": 432, "name": "Just Enough Items", "slug": "jei",
		"summary": "物品配方", "downloadCount": 500, "classId": 6,
		"categories":   []map[string]any{{"id": 1, "name": "API"}},
		"logo":         map[string]any{"thumbnailUrl": "https://cdn.example/logo.png"},
		"dateModified": "2024-01-02T03:04:05Z",
	}
	mux.HandleFunc("/v1/mods/238222", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{"data": modJSON})
	})
	mux.HandleFunc("/v1/mods/238222/files", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("index") != "0" || q.Get("pageSize") != "50" || q.Get("gameVersion") != "" || q.Get("modLoaderType") != "" {
			t.Errorf("文件查询参数不符: %v", q)
		}
		writeJSON(t, w, http.StatusOK, map[string]any{
			"data": []map[string]any{{
				"id": 999, "modId": 238222, "displayName": "JEI 1.0", "fileName": "jei-1.0.jar",
				"releaseType": 1, "fileDate": "2024-01-01T00:00:00Z", "fileLength": 321,
				"downloadUrl": "", "fileFingerprint": 123456,
				"hashes":       []map[string]any{{"value": "deadbeef", "algo": 1}},
				"gameVersions": []string{"1.20.1", "Forge", "Client"},
				"dependencies": []map[string]any{
					{"modId": 111, "relationType": 3, "fileId": 222},
					{"modId": 333, "relationType": 5},
				},
			}},
			"pagination": map[string]any{"index": 0, "pageSize": 50, "resultCount": 1, "totalCount": 1},
		})
	})
	mux.HandleFunc("/v1/mods/238222/files/999/download-url", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{"data": "https://cdn.example/jei.jar"})
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "cf-secret" {
			t.Errorf("x-api-key = %q，期望 cf-secret", r.Header.Get("x-api-key"))
		}
		if r.Header.Get("User-Agent") != "kusa" {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}
		mux.ServeHTTP(w, r)
	}))
	defer srv.Close()

	c := newTestClient(t, srv.URL, srv.URL, keys, st, nil)
	res, err := c.Search(ctx, Query{
		Source: CurseForge, Search: "jei", ProjectType: Mod,
		GameVersion: "1.20.1", Loader: "fabric", Sort: "downloads", Page: 1, PageSize: 10,
	})
	if err != nil {
		t.Fatalf("Search() 出错: %v", err)
	}
	if len(res.Projects) != 1 || res.Total != 1 {
		t.Fatalf("SearchResult = %+v", res)
	}
	p := res.Projects[0]
	if p.Source != CurseForge || p.ID != "238222" || p.Slug != "jei" || p.Title != "Just Enough Items" || p.Downloads != 500 {
		t.Errorf("Project 映射不符: %+v", p)
	}
	if len(p.Categories) != 1 || p.Categories[0] != "API" {
		t.Errorf("Categories 映射不符: %+v", p.Categories)
	}

	got, err := c.Project(ctx, CurseForge, "238222")
	if err != nil {
		t.Fatalf("Project() 出错: %v", err)
	}
	if got.ID != "238222" {
		t.Errorf("Project() = %+v", got)
	}

	files, err := c.Files(ctx, CurseForge, "238222", FileFilter{GameVersion: "1.20.1", Loader: "forge", ReleaseType: Release})
	if err != nil {
		t.Fatalf("Files() 出错: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("Files() 返回 %d 条，期望 1 条", len(files))
	}
	f := files[0]
	if f.ID != "999" || f.Name != "jei-1.0.jar" || f.Version != "JEI 1.0" || f.URL != "https://cdn.example/jei.jar" {
		t.Errorf("File 映射不符: %+v", f)
	}
	if f.SHA1 != "deadbeef" || f.Murmur2 != "123456" || f.Size != 321 || f.ReleaseType != Release {
		t.Errorf("File 校验字段不符: %+v", f)
	}
	if len(f.Dependencies) != 2 {
		t.Fatalf("依赖条数 = %d，期望 2", len(f.Dependencies))
	}
	if f.Dependencies[0] != (Dependency{Source: CurseForge, ProjectID: "111", FileID: "222", Type: DepRequired}) {
		t.Errorf("必需依赖映射不符: %+v", f.Dependencies[0])
	}
	if f.Dependencies[1] != (Dependency{Source: CurseForge, ProjectID: "333", Type: DepIncompatible}) {
		t.Errorf("不兼容依赖映射不符: %+v", f.Dependencies[1])
	}
}

func TestCurseForgeNoKey(t *testing.T) {
	ctx := context.Background()
	st := NewCacheStore(t.TempDir())
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	for _, keys := range []KeyProvider{nil, &fakeKeys{err: ErrAPIKeyMissing}, &fakeKeys{key: ""}} {
		c := newTestClient(t, srv.URL, srv.URL, keys, st, nil)
		if _, err := c.Search(ctx, Query{Source: CurseForge, Search: "jei"}); !errors.Is(err, ErrAPIKeyMissing) {
			t.Errorf("Search 无 key 错误 = %v，期望 ErrAPIKeyMissing", err)
		}
		if _, err := c.Project(ctx, CurseForge, "238222"); !errors.Is(err, ErrAPIKeyMissing) {
			t.Errorf("Project 无 key 错误 = %v，期望 ErrAPIKeyMissing", err)
		}
		if _, err := c.Files(ctx, CurseForge, "238222", FileFilter{}); !errors.Is(err, ErrAPIKeyMissing) {
			t.Errorf("Files 无 key 错误 = %v，期望 ErrAPIKeyMissing", err)
		}
	}
	if hits.Load() != 0 {
		t.Errorf("无 key 时不应发起任何 HTTP 请求，实际 %d 次", hits.Load())
	}
}

func TestCurseForgeDataPackAndWorldClassIDs(t *testing.T) {
	ctx := context.Background()
	st := NewCacheStore(t.TempDir())
	cases := []struct {
		projectType ProjectType
		wantClassID string
	}{
		{DataPack, "6945"},
		{World, "17"},
	}
	for _, tc := range cases {
		var gotClassID string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotClassID = r.URL.Query().Get("classId")
			writeJSON(t, w, http.StatusOK, map[string]any{
				"data":       []map[string]any{},
				"pagination": map[string]any{"index": 0, "pageSize": 20, "resultCount": 0, "totalCount": 0},
			})
		}))
		c := newTestClient(t, srv.URL, srv.URL, &fakeKeys{key: "k"}, st, nil)
		if _, err := c.Search(ctx, Query{Source: CurseForge, ProjectType: tc.projectType}); err != nil {
			srv.Close()
			t.Fatalf("%s 搜索出错: %v", tc.projectType, err)
		}
		srv.Close()
		if gotClassID != tc.wantClassID {
			t.Errorf("%s classId = %q，期望 %q", tc.projectType, gotClassID, tc.wantClassID)
		}
	}
}

func TestCurseForgeHTTPErrors(t *testing.T) {
	ctx := context.Background()
	st := NewCacheStore(t.TempDir())
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/mods/403":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("forbidden"))
		case "/v1/mods/429":
			calls.Add(1)
			w.WriteHeader(http.StatusTooManyRequests)
		}
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL, srv.URL, &fakeKeys{key: "k"}, st, nil)
	c.api.MaxAttempts = 2

	if _, err := c.Project(ctx, CurseForge, "403"); err == nil || errors.Is(err, ErrAPIKeyMissing) {
		t.Errorf("403 错误 = %v，期望非空且非 ErrAPIKeyMissing", err)
	}
	if calls.Load() != 0 {
		t.Errorf("403 不应触发重试")
	}
	if _, err := c.Project(ctx, CurseForge, "429"); !errors.Is(err, ErrRateLimited) {
		t.Errorf("429 错误 = %v，期望 ErrRateLimited", err)
	}
	if calls.Load() != 2 {
		t.Errorf("429 尝试次数 = %d，期望 2", calls.Load())
	}
}

func TestCurseForgeFilesByIDs(t *testing.T) {
	ctx := context.Background()
	st := NewCacheStore(t.TempDir())
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/mods/files", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("方法 = %s，期望 POST", r.Method)
		}
		writeJSON(t, w, http.StatusOK, map[string]any{
			"data": []map[string]any{{
				"id": 777, "modId": 111, "displayName": "Dep 1", "fileName": "dep.jar",
				"releaseType": 1, "fileDate": "2024-01-01T00:00:00Z", "fileLength": 10,
				"downloadUrl":  "https://cdn.example/dep.jar",
				"hashes":       []map[string]any{{"value": "dep-sha1", "algo": 1}},
				"gameVersions": []string{"1.20.1", "Fabric"},
			}},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := newTestClient(t, srv.URL, srv.URL, &fakeKeys{key: "k"}, st, nil)
	// 通过依赖解析的必需依赖（指定 FileID）触发按 ID 取文件。
	target := File{
		ID: "root", Name: "root.jar", URL: "https://cdn.example/root.jar", Size: 1, ReleaseType: Release,
		Dependencies: []Dependency{{Source: CurseForge, ProjectID: "111", FileID: "777", Type: DepRequired}},
	}
	plan, err := c.ResolveDependencies(ctx, target, DepOptions{GameVersion: "1.20.1", Loader: "fabric"})
	if err != nil {
		t.Fatalf("ResolveDependencies() 出错: %v", err)
	}
	if len(plan.Files) != 2 || plan.Files[1].ID != "777" || plan.Files[1].URL != "https://cdn.example/dep.jar" {
		t.Fatalf("计划文件不符: %+v", plan.Files)
	}
}

func TestSecretKeyProvider(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	p := xorProtector{key: 0x33}
	kp := NewSecretKeyProvider(dir, p)

	if _, err := kp.CurseForgeAPIKey(ctx); !errors.Is(err, ErrAPIKeyMissing) {
		t.Fatalf("未配置时错误 = %v，期望 ErrAPIKeyMissing", err)
	}
	if err := kp.SetCurseForgeAPIKey(ctx, "  cf-key-123  "); err != nil {
		t.Fatalf("SetCurseForgeAPIKey() 出错: %v", err)
	}
	got, err := kp.CurseForgeAPIKey(ctx)
	if err != nil || got != "cf-key-123" {
		t.Fatalf("CurseForgeAPIKey() = (%q, %v)，期望 cf-key-123", got, err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, SecretCurseForgeAPIKey+".enc"))
	if err != nil {
		t.Fatalf("读取密文失败: %v", err)
	}
	if strings.Contains(string(raw), "cf-key-123") {
		t.Error("密文文件不应包含明文 key")
	}
	if _, err := store.GetSecret(ctx, dir, p, SecretCurseForgeAPIKey); err != nil {
		t.Errorf("store.GetSecret() 读取失败: %v", err)
	}
	if err := kp.SetCurseForgeAPIKey(ctx, "   "); err == nil {
		t.Error("空白 key 写入应报错")
	}
	if _, err := NewSecretKeyProvider(dir, nil).CurseForgeAPIKey(ctx); err == nil || errors.Is(err, ErrAPIKeyMissing) {
		t.Errorf("缺少 protector 应返回能力错误而非 ErrAPIKeyMissing: %v", err)
	}
}

func TestMurmur2Fingerprint(t *testing.T) {
	cases := []struct {
		data string
		want uint32
	}{
		{"hello", 0x2631918e},
		{"kusa-mod-file", 0x6707f4e9},
		{"", 0x5bd15e36},
	}
	for _, tc := range cases {
		if got := Murmur2Fingerprint([]byte(tc.data)); got != tc.want {
			t.Errorf("Murmur2Fingerprint(%q) = %#x，期望 %#x", tc.data, got, tc.want)
		}
	}
}
