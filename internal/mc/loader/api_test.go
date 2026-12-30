package loader

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
)

// fakeFetcher 是按 URL 配置响应的测试 Fetcher，并记录调用顺序。
type fakeFetcher struct {
	mu     sync.Mutex
	routes map[string]func(url string) ([]byte, error)
	calls  []string
}

func newFakeFetcher() *fakeFetcher {
	return &fakeFetcher{routes: make(map[string]func(string) ([]byte, error))}
}

func (f *fakeFetcher) on(url, body string) {
	f.onFunc(url, func(string) ([]byte, error) { return []byte(body), nil })
}

func (f *fakeFetcher) onErr(url string, err error) {
	f.onFunc(url, func(string) ([]byte, error) { return nil, err })
}

func (f *fakeFetcher) onFunc(url string, fn func(url string) ([]byte, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes[url] = fn
}

func (f *fakeFetcher) Fetch(ctx context.Context, url string) ([]byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, url)
	fn := f.routes[url]
	f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if fn == nil {
		return nil, fmt.Errorf("fakeFetcher: 未配置 %s", url)
	}
	return fn(url)
}

func (f *fakeFetcher) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.calls))
	copy(out, f.calls)
	return out
}

func (f *fakeFetcher) ResetCalls() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = nil
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return string(b)
}
