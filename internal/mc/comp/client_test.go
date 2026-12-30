package comp

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/NoelOrin/kusa/internal/net"
)

func TestClientNewRequiresStore(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Fatal("缺少 Store 时 New() 应报错")
	}
}

func TestClientEndToEndDownload(t *testing.T) {
	ctx := context.Background()
	rootContent := []byte("root mod bytes")
	depContent := []byte("dependency bytes")
	rootSum := sha1.Sum(rootContent)
	depSum := sha1.Sum(depContent)
	rootSHA1 := hex.EncodeToString(rootSum[:])
	depSHA1 := hex.EncodeToString(depSum[:])

	var fileHits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/search", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{
			"hits": []map[string]any{{
				"project_id": "proj-lith", "slug": "lithium", "title": "Lithium",
				"description": "优化", "categories": []string{"optimization"}, "downloads": 1,
				"icon_url": "https://cdn.example/i.png", "date_modified": "2024-01-02T03:04:05Z", "project_type": "mod",
			}},
			"offset": 0, "limit": 20, "total_hits": 1,
		})
	})
	mux.HandleFunc("/v2/project/proj-lith/version", func(w http.ResponseWriter, r *http.Request) {
		scheme := "http://" + r.Host
		writeJSON(t, w, http.StatusOK, []map[string]any{{
			"id": "lith-ver", "project_id": "proj-lith", "version_number": "1.0", "version_type": "release",
			"date_published": "2024-01-01T00:00:00Z", "game_versions": []string{"1.20.1"}, "loaders": []string{"fabric"},
			"files": []map[string]any{{
				"url": scheme + "/files/lithium.jar", "filename": "lithium-1.0.jar", "primary": true,
				"size": len(rootContent), "hashes": map[string]string{"sha1": rootSHA1, "sha512": strings.Repeat("a", 128)},
			}},
			"dependencies": []map[string]any{{"project_id": "proj-dep", "dependency_type": "required"}},
		}})
	})
	mux.HandleFunc("/v2/project/proj-dep/version", func(w http.ResponseWriter, r *http.Request) {
		scheme := "http://" + r.Host
		writeJSON(t, w, http.StatusOK, []map[string]any{{
			"id": "dep-ver", "project_id": "proj-dep", "version_number": "1.0", "version_type": "release",
			"date_published": "2024-01-01T00:00:00Z", "game_versions": []string{"1.20.1"}, "loaders": []string{"fabric"},
			"files": []map[string]any{{
				"url": scheme + "/files/dep.jar", "filename": "dep-1.0.jar", "primary": true,
				"size": len(depContent), "hashes": map[string]string{"sha1": depSHA1, "sha512": strings.Repeat("b", 128)},
			}},
		}})
	})
	mux.HandleFunc("/files/lithium.jar", func(w http.ResponseWriter, r *http.Request) {
		fileHits.Add(1)
		_, _ = w.Write(rootContent)
	})
	mux.HandleFunc("/files/dep.jar", func(w http.ResponseWriter, r *http.Request) {
		fileHits.Add(1)
		_, _ = w.Write(depContent)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	st := NewCacheStore(t.TempDir())
	c := newTestClient(t, srv.URL, srv.URL, nil, st, nil)
	res, err := c.Search(ctx, Query{Source: Modrinth, Search: "lithium", ProjectType: Mod, GameVersion: "1.20.1", Loader: "fabric"})
	if err != nil || len(res.Projects) != 1 {
		t.Fatalf("Search() = (%+v, %v)", res, err)
	}
	files, err := c.Files(ctx, Modrinth, res.Projects[0].ID, FileFilter{GameVersion: "1.20.1", Loader: "fabric", ReleaseType: Release})
	if err != nil || len(files) != 1 {
		t.Fatalf("Files() = (%+v, %v)", files, err)
	}
	plan, err := c.ResolveDependencies(ctx, files[0], DepOptions{GameVersion: "1.20.1", Loader: "fabric"})
	if err != nil {
		t.Fatalf("ResolveDependencies() 出错: %v", err)
	}
	if len(plan.Files) != 2 {
		t.Fatalf("计划应含目标与依赖 2 个文件: %+v", plan.Files)
	}
	modsDir := filepath.Join(t.TempDir(), "mods")
	var progressCalls atomic.Int32
	downloaded, err := c.Download(ctx, plan, modsDir, func(net.Progress) { progressCalls.Add(1) })
	if err != nil {
		t.Fatalf("Download() 出错: %v", err)
	}
	if len(downloaded) != 2 {
		t.Fatalf("Downloaded 条数 = %d，期望 2", len(downloaded))
	}
	for _, d := range downloaded {
		data, err := os.ReadFile(d.Path)
		if err != nil {
			t.Fatalf("读取落盘文件 %s 失败: %v", d.Path, err)
		}
		want := rootContent
		if d.File.ID == "dep-ver" {
			want = depContent
		}
		if string(data) != string(want) {
			t.Errorf("文件 %s 内容不符: %q", d.Path, data)
		}
		if filepath.Dir(d.Path) != modsDir {
			t.Errorf("落盘目录 = %s，期望 %s", filepath.Dir(d.Path), modsDir)
		}
	}
	if progressCalls.Load() == 0 {
		t.Error("Download 应回调进度")
	}

	// 已存在且校验通过的文件应跳过传输。
	before := fileHits.Load()
	if _, err := c.Download(ctx, plan, modsDir, nil); err != nil {
		t.Fatalf("二次 Download() 出错: %v", err)
	}
	if fileHits.Load() != before {
		t.Errorf("已存在校验通过文件不应重新下载，请求数 %d → %d", before, fileHits.Load())
	}
}

func TestClientDownloadChecksumMismatchNoLeftover(t *testing.T) {
	ctx := context.Background()
	content := []byte("actual content")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(content)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL, srv.URL, nil, NewCacheStore(t.TempDir()), net.New(2))
	plan := InstallPlan{
		Files: []File{{
			ID: "f1", Name: "bad.jar", Version: "1",
			URL: srv.URL + "/bad.jar", SHA1: strings.Repeat("0", 40), Size: int64(len(content)), ReleaseType: Release,
		}},
	}
	modsDir := filepath.Join(t.TempDir(), "mods")
	_, err := c.Download(ctx, plan, modsDir, nil)
	if !errors.Is(err, net.ErrChecksumMismatch) {
		t.Fatalf("Download() 错误 = %v，期望 ErrChecksumMismatch", err)
	}
	entries, err := os.ReadDir(modsDir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("ReadDir 出错: %v", err)
	}
	for _, e := range entries {
		t.Errorf("校验失败后不应残留文件: %s", e.Name())
	}
}

func TestClientDownloadCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := newTestClient(t, "http://127.0.0.1:1", "http://127.0.0.1:1", nil, NewCacheStore(t.TempDir()), net.New(2))
	plan := InstallPlan{
		Files: []File{{ID: "f1", Name: "a.jar", URL: "http://127.0.0.1:1/a.jar", Size: 1, ReleaseType: Release}},
	}
	modsDir := filepath.Join(t.TempDir(), "mods")
	if _, err := c.Download(ctx, plan, modsDir, nil); err == nil {
		t.Fatal("已取消的 ctx 应使 Download 报错")
	}
	entries, _ := os.ReadDir(modsDir)
	for _, e := range entries {
		t.Errorf("取消后不应残留文件: %s", e.Name())
	}
}

func TestClientFavorites(t *testing.T) {
	ctx := context.Background()
	st := NewCacheStore(t.TempDir())
	c := newTestClient(t, "http://127.0.0.1:1", "http://127.0.0.1:1", nil, st, nil)
	if err := c.ToggleFavorite(ctx, Modrinth, "proj-1", true); err != nil {
		t.Fatalf("ToggleFavorite() 出错: %v", err)
	}
	favs, err := c.Favorites(ctx)
	if err != nil || len(favs) != 1 || favs[0].ProjectID != "proj-1" {
		t.Fatalf("Favorites() = (%+v, %v)", favs, err)
	}
	if err := c.ToggleFavorite(ctx, Modrinth, "proj-1", false); err != nil {
		t.Fatalf("取消收藏出错: %v", err)
	}
	favs, err = c.Favorites(ctx)
	if err != nil || len(favs) != 0 {
		t.Fatalf("取消后 Favorites() = (%+v, %v)", favs, err)
	}
	if err := c.ToggleFavorite(ctx, Source("bad"), "x", true); !errors.Is(err, ErrInvalid) {
		t.Errorf("非法 Source 错误 = %v，期望 ErrInvalid", err)
	}
}
