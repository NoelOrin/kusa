package comp

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/net"
)

// fakeKeys 是可编程的 KeyProvider 替身。
type fakeKeys struct {
	key   string
	err   error
	calls int
}

func (f *fakeKeys) CurseForgeAPIKey(context.Context) (string, error) {
	f.calls++
	return f.key, f.err
}

// newTestClient 构造使用 httptest 基址与瞬时重试的客户端。
func newTestClient(t *testing.T, modrinthBase, curseForgeBase string, keys KeyProvider, st Store, dl *net.Downloader) *Client {
	t.Helper()
	c, err := New(Options{Config: config.Default(), Keys: keys, Store: st, Downloader: dl})
	if err != nil {
		t.Fatalf("New() 出错: %v", err)
	}
	c.api.ModrinthBaseURL = modrinthBase
	c.api.CurseForgeBaseURL = curseForgeBase
	c.api.RetryBaseDelay = time.Millisecond
	return c
}

// writeJSON 以指定状态码写出 JSON 响应。
func writeJSON(t *testing.T, w http.ResponseWriter, status int, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Errorf("编码响应失败: %v", err)
	}
}
