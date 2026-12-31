package version

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dl "github.com/NoelOrin/kusa/internal/net"
)

const bmclapiBase = "https://bmclapi2.bangbang93.com"

// rewriteFetcher 只访问本地 httptest 服务，把内置官方/BMCLAPI 前缀映射到测试地址。
type rewriteFetcher struct {
	client  *http.Client
	rewrite map[string]string
}

func (f rewriteFetcher) Fetch(ctx context.Context, url string) ([]byte, error) {
	for prefix, target := range f.rewrite {
		if strings.HasPrefix(url, prefix) {
			url = target + strings.TrimPrefix(url, prefix)
			break
		}
	}
	if !strings.HasPrefix(url, "http://127.0.0.1") {
		return nil, fmt.Errorf("offline: %s", url)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func sha1Hex(data []byte) string {
	sum := sha1.Sum(data)
	return hex.EncodeToString(sum[:])
}

func TestCatalogListMirrorsAndCacheFallback(t *testing.T) {
	listBody := []byte(`{"latest":{"release":"1.20.4"},"versions":[{"id":"1.20.4","type":"release","url":"https://piston-meta.mojang.com/v1/packages/abc/1.20.4.json","sha1":"deadbeef"}]}`)
	var officialHits int
	official := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		officialHits++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer official.Close()
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(listBody)
	}))
	defer mirror.Close()

	cacheDir := t.TempDir()
	c, err := NewCatalog(CatalogOptions{
		Fetcher:      rewriteFetcher{client: mirror.Client(), rewrite: map[string]string{officialMetaBase: official.URL, bmclapiBase: mirror.URL}},
		CacheDir:     cacheDir,
		PreferMojang: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := c.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if officialHits != 1 || len(list.Versions) != 1 || list.Latest["release"] != "1.20.4" {
		t.Fatalf("镜像切换失败: hits=%d list=%+v", officialHits, list)
	}
	if c.Stale() {
		t.Fatal("首次成功不应标记 stale")
	}
	if _, err := os.Stat(filepath.Join(cacheDir, "manifest.json")); err != nil {
		t.Fatalf("清单缓存未落盘: %v", err)
	}

	// 全部源失败时回退过期缓存并标记 Stale。
	c, err = NewCatalog(CatalogOptions{
		Fetcher:      rewriteFetcher{client: official.Client(), rewrite: map[string]string{officialMetaBase: official.URL, bmclapiBase: official.URL}},
		CacheDir:     cacheDir,
		PreferMojang: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	staleList, err := c.List(context.Background())
	if err != nil || !c.Stale() || len(staleList.Versions) != 1 {
		t.Fatalf("过期缓存回退失败: list=%+v stale=%v err=%v", staleList, c.Stale(), err)
	}
}

func TestCatalogFetchChecksumMismatchSwitchesSource(t *testing.T) {
	good := []byte(`{"id":"1.20.4","mainClass":"net.minecraft.client.main.Main","assets":"5"}`)
	bad := []byte(`{"id":"1.20.4","mainClass":"tampered"}`)
	var primaryHits int
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "version_manifest") {
			fmt.Fprintf(w, `{"latest":{"release":"1.20.4"},"versions":[{"id":"1.20.4","url":"https://piston-meta.mojang.com/v1/1.20.4.json","sha1":"%s"}]}`, sha1Hex(good))
			return
		}
		primaryHits++
		_, _ = w.Write(bad)
	}))
	defer primary.Close()
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "version_manifest") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(good)
	}))
	defer mirror.Close()

	c, err := NewCatalog(CatalogOptions{
		Fetcher:      rewriteFetcher{client: primary.Client(), rewrite: map[string]string{officialMetaBase: primary.URL, bmclapiBase: primary.URL, "https://piston-meta.mojang.com": mirror.URL}},
		PreferMojang: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	m, err := c.Fetch(context.Background(), "1.20.4")
	if err != nil || m.MainClass != "net.minecraft.client.main.Main" || primaryHits != 1 {
		t.Fatalf("校验和不匹配应换源: m=%+v hits=%d err=%v", m, primaryHits, err)
	}
}

func TestCatalogFetchAllChecksumMismatch(t *testing.T) {
	good := []byte(`{"id":"1.20.4"}`)
	bad := []byte(`{"id":"1.20.4","mainClass":"tampered"}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "version_manifest") {
			fmt.Fprintf(w, `{"latest":{"release":"1.20.4"},"versions":[{"id":"1.20.4","url":"https://piston-meta.mojang.com/v1/1.20.4.json","sha1":"%s"}]}`, sha1Hex(good))
			return
		}
		_, _ = w.Write(bad)
	}))
	defer srv.Close()
	c, err := NewCatalog(CatalogOptions{
		Fetcher:      rewriteFetcher{client: srv.Client(), rewrite: map[string]string{officialMetaBase: srv.URL, bmclapiBase: srv.URL, "https://piston-meta.mojang.com": srv.URL}},
		PreferMojang: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Fetch(context.Background(), "1.20.4")
	if !errors.Is(err, dl.ErrChecksumMismatch) || !errors.Is(err, ErrNotFound) {
		t.Fatalf("应同时包装校验和错误与 ErrNotFound, got %v", err)
	}
}

func TestCatalogResolveInheritanceAndAssetIndex(t *testing.T) {
	assetIndex := []byte(`{"id":"5","objects":{"minecraft/sounds.ogg":{"hash":"abcdef","size":12}}}`)
	vanilla := []byte(fmt.Sprintf(`{"id":"1.20.4","assets":"5","assetIndex":{"id":"5","url":"https://piston-meta.mojang.com/assets/5.json","sha1":"%s"},"libraries":[{"name":"com.mojang:vanilla:1.0"}]}`, sha1Hex(assetIndex)))
	child := []byte(`{"id":"fabric-1.20.4","inheritsFrom":"1.20.4","libraries":[{"name":"net.fabricmc:fabric-loader:0.15"}]}`)
	manifestList := []byte(`{"latest":{"release":"1.20.4"},"versions":[{"id":"1.20.4","url":"https://piston-meta.mojang.com/v1/1.20.4.json"},{"id":"fabric-1.20.4","url":"https://piston-meta.mojang.com/v1/fabric.json"}]}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "version_manifest"):
			_, _ = w.Write(manifestList)
		case strings.Contains(r.URL.Path, "assets/5.json"):
			_, _ = w.Write(assetIndex)
		case strings.Contains(r.URL.Path, "fabric.json"):
			_, _ = w.Write(child)
		default:
			_, _ = w.Write(vanilla)
		}
	}))
	defer srv.Close()
	c, err := NewCatalog(CatalogOptions{
		Fetcher:      rewriteFetcher{client: srv.Client(), rewrite: map[string]string{officialMetaBase: srv.URL, bmclapiBase: srv.URL, "https://piston-meta.mojang.com": srv.URL}},
		PreferMojang: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	m, err := c.Resolve(context.Background(), "fabric-1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Libraries) != 2 || m.Libraries[0].Name != "net.fabricmc:fabric-loader:0.15" || m.Assets != "5" {
		t.Fatalf("继承链合并错误: %+v", m)
	}
	index, err := c.AssetIndex(context.Background(), m)
	if err != nil || len(index.Objects) != 1 || index.Objects["minecraft/sounds.ogg"].Hash != "abcdef" {
		t.Fatalf("资源索引解析错误: %+v err=%v", index, err)
	}
}

func TestCatalogResolveCycleAndMissingAncestor(t *testing.T) {
	a := []byte(`{"id":"a","inheritsFrom":"b"}`)
	b := []byte(`{"id":"b","inheritsFrom":"a"}`)
	manifestList := []byte(`{"latest":{},"versions":[{"id":"a","url":"https://piston-meta.mojang.com/v1/a.json"},{"id":"b","url":"https://piston-meta.mojang.com/v1/b.json"},{"id":"orphan","url":"https://piston-meta.mojang.com/v1/orphan.json"}]}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "version_manifest"):
			_, _ = w.Write(manifestList)
		case strings.Contains(r.URL.Path, "a.json"):
			_, _ = w.Write(a)
		case strings.Contains(r.URL.Path, "b.json"):
			_, _ = w.Write(b)
		default:
			_, _ = w.Write([]byte(`{"id":"orphan","inheritsFrom":"missing-parent"}`))
		}
	}))
	defer srv.Close()
	c, err := NewCatalog(CatalogOptions{
		Fetcher:      rewriteFetcher{client: srv.Client(), rewrite: map[string]string{officialMetaBase: srv.URL, bmclapiBase: srv.URL, "https://piston-meta.mojang.com": srv.URL}},
		PreferMojang: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Resolve(context.Background(), "a"); !errors.Is(err, ErrCycle) {
		t.Fatalf("环应返回 ErrCycle, got %v", err)
	}
	if _, err := c.Resolve(context.Background(), "orphan"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("缺祖先应返回 ErrNotFound, got %v", err)
	}
}

func TestCatalogInvalidJSONDoesNotCache(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{"))
	}))
	defer srv.Close()
	cacheDir := t.TempDir()
	c, err := NewCatalog(CatalogOptions{
		Fetcher:      rewriteFetcher{client: srv.Client(), rewrite: map[string]string{officialMetaBase: srv.URL, bmclapiBase: srv.URL}},
		CacheDir:     cacheDir,
		PreferMojang: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.List(context.Background()); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("非法清单应返回 ErrInvalidManifest, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, "manifest.json")); !os.IsNotExist(err) {
		t.Fatalf("非法清单不应写缓存: %v", err)
	}
}

func TestCatalogCorruptCacheRefetches(t *testing.T) {
	listBody := []byte(`{"latest":{"release":"1.20.4"},"versions":[{"id":"1.20.4"}]}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(listBody)
	}))
	defer srv.Close()
	cacheDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(cacheDir, "manifest.json"), []byte("corrupt"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := NewCatalog(CatalogOptions{
		Fetcher:      rewriteFetcher{client: srv.Client(), rewrite: map[string]string{officialMetaBase: srv.URL, bmclapiBase: srv.URL}},
		CacheDir:     cacheDir,
		PreferMojang: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := c.List(context.Background())
	if err != nil || len(list.Versions) != 1 || c.Stale() {
		t.Fatalf("损坏缓存应重拉: list=%+v stale=%v err=%v", list, c.Stale(), err)
	}
}

func TestCatalogFetchMissingID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"latest":{},"versions":[]}`))
	}))
	defer srv.Close()
	c, err := NewCatalog(CatalogOptions{
		Fetcher:      rewriteFetcher{client: srv.Client(), rewrite: map[string]string{officialMetaBase: srv.URL, bmclapiBase: srv.URL}},
		PreferMojang: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Fetch(context.Background(), "no-such-version"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("缺版本应返回 ErrNotFound, got %v", err)
	}
}

// stubFetcher 按地址返回预设内容并统计调用次数，用于离线与缓存命中场景。
type stubFetcher struct {
	calls int
	data  []byte
	err   error
}

func (f *stubFetcher) Fetch(_ context.Context, url string) ([]byte, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.data, nil
}

func TestCatalogAssetIndexReusesLocalFileAndCache(t *testing.T) {
	indexBody := []byte(`{"id":"5","objects":{"minecraft/sounds.ogg":{"hash":"abcdef","size":12}}}`)
	m := Manifest{ID: "1.20.4", Assets: "5", AssetIndex: &AssetIndex{
		ID: "5", URL: "https://piston-meta.mojang.com/assets/5.json", SHA1: sha1Hex(indexBody),
	}}
	gameRoot := t.TempDir()
	cacheDir := t.TempDir()
	fetcher := &stubFetcher{data: indexBody}
	ctx := context.Background()
	c, err := NewCatalog(CatalogOptions{Fetcher: fetcher, CacheDir: cacheDir, GameRoot: gameRoot, PreferMojang: true})
	if err != nil {
		t.Fatal(err)
	}

	// 已安装的 assets/indexes/<id>.json 校验通过时不再联网。
	localPath := filepath.Join(gameRoot, "assets", "indexes", "5.json")
	if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localPath, indexBody, 0o644); err != nil {
		t.Fatal(err)
	}
	index, err := c.AssetIndex(ctx, m)
	if err != nil || len(index.Objects) != 1 || fetcher.calls != 0 {
		t.Fatalf("本地资源索引未命中: index=%+v calls=%d err=%v", index, fetcher.calls, err)
	}

	// 本地文件缺失时回退 Catalog 磁盘缓存；网络不可用也能拿到索引，并落盘缓存供后续复用。
	if err := os.Remove(localPath); err != nil {
		t.Fatal(err)
	}
	if _, err := c.AssetIndex(ctx, m); err != nil || fetcher.calls != 1 {
		t.Fatalf("首次联网获取失败: calls=%d err=%v", fetcher.calls, err)
	}
	fetcher.err = errors.New("offline")
	callsBefore := fetcher.calls
	if index, err := c.AssetIndex(ctx, m); err != nil || len(index.Objects) != 1 || fetcher.calls <= callsBefore {
		t.Fatalf("缓存回退失败: index=%+v calls=%d err=%v", index, fetcher.calls, err)
	}

	// 缓存内容与清单摘要不符时不能命中，需要重新联网。
	if err := os.WriteFile(filepath.Join(cacheDir, assetIndexCacheName("5")), []byte(`{"id":"5","objects":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.AssetIndex(ctx, m); err == nil {
		t.Fatal("损坏缓存不应命中")
	}
}
