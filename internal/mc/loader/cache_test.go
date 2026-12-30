package loader

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/config"
)

func TestRegistryCacheHitAndCorruptRefetch(t *testing.T) {
	fetcher := newFakeFetcher()
	fetcher.on(fabricListMirrorURL, fabricListJSON(t))
	cacheDir := t.TempDir()
	registry := NewRegistry(fetcher, config.Launcher{})
	registry.CacheDir = cacheDir
	first, err := registry.Versions(context.Background(), Fabric, "1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	if len(fetcher.Calls()) != 1 {
		t.Fatalf("首次应拉取一次，got %v", fetcher.Calls())
	}
	fetcher.ResetCalls()
	second, err := registry.Versions(context.Background(), Fabric, "1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	if len(fetcher.Calls()) != 0 {
		t.Fatalf("TTL 内应命中缓存，got %v", fetcher.Calls())
	}
	if len(second) != len(first) || second[0].Version != first[0].Version {
		t.Fatalf("缓存内容不一致: %+v vs %+v", second, first)
	}

	if err := os.WriteFile(cachePath(cacheDir, Fabric, "1.20.4"), []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	fetcher.ResetCalls()
	third, err := registry.Versions(context.Background(), Fabric, "1.20.4")
	if err != nil {
		t.Fatal(err)
	}
	if len(fetcher.Calls()) != 1 {
		t.Fatalf("损坏缓存应重新拉取，got %v", fetcher.Calls())
	}
	if third[0].Version != "0.16.0" {
		t.Fatalf("third = %+v", third)
	}
}

func TestRegistryUpstreamFailureKeepsCache(t *testing.T) {
	cacheDir := t.TempDir()
	old := cacheFile{
		FetchedAt: time.Now().Add(-2 * time.Hour),
		Entries:   []Entry{{Kind: Fabric, GameVersion: "1.20.4", Version: "old", ReleaseType: "stable"}},
	}
	oldData, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	path := cachePath(cacheDir, Fabric, "1.20.4")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, oldData, 0o644); err != nil {
		t.Fatal(err)
	}
	fetcher := newFakeFetcher()
	fetcher.onErr(fabricListMirrorURL, errors.New("network down"))
	fetcher.onErr(fabricListOfficialURL, errors.New("official down"))
	registry := NewRegistry(fetcher, config.Launcher{})
	registry.CacheDir = cacheDir
	_, err = registry.Versions(context.Background(), Fabric, "1.20.4")
	if err == nil {
		t.Fatal("上游全失败应返回错误")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cached cacheFile
	if err := json.Unmarshal(after, &cached); err != nil {
		t.Fatal(err)
	}
	if len(cached.Entries) != 1 || cached.Entries[0].Version != "old" {
		t.Fatalf("失败不应覆盖旧缓存: %+v", cached)
	}
	if !cached.FetchedAt.Equal(old.FetchedAt) {
		t.Fatalf("旧缓存时间被修改: %v -> %v", old.FetchedAt, cached.FetchedAt)
	}
}
