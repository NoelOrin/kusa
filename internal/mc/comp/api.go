package comp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAPITimeout  = 30 * time.Second
	defaultMaxAttempts = 3
	defaultRetryBase   = 300 * time.Millisecond
	maxResponseBytes   = 8 << 20
)

// APIClient 负责两站的 JSON 元数据请求，不下载资源文件。
type APIClient struct {
	// HTTPClient 是带超时的请求客户端；零值使用默认超时。
	HTTPClient *http.Client
	// ModrinthBaseURL 是 Modrinth API 基址。
	ModrinthBaseURL string
	// CurseForgeBaseURL 是 CurseForge API 基址。
	CurseForgeBaseURL string
	// MaxAttempts 是 429/5xx 的最大尝试次数（含首次）。
	MaxAttempts int
	// RetryBaseDelay 是指数退避的初始等待时长。
	RetryBaseDelay time.Duration
}

// NewAPIClient 构造带超时的 API 客户端。
func NewAPIClient(timeout time.Duration) *APIClient {
	if timeout <= 0 {
		timeout = defaultAPITimeout
	}
	return &APIClient{
		HTTPClient:        &http.Client{Timeout: timeout},
		ModrinthBaseURL:   "https://api.modrinth.com",
		CurseForgeBaseURL: "https://api.curseforge.com",
		MaxAttempts:       defaultMaxAttempts,
		RetryBaseDelay:    defaultRetryBase,
	}
}

// applyDefaults 补齐零值字段，支持直接构造的 APIClient。
func (a *APIClient) applyDefaults() {
	if a.HTTPClient == nil {
		a.HTTPClient = &http.Client{Timeout: defaultAPITimeout}
	}
	if a.ModrinthBaseURL == "" {
		a.ModrinthBaseURL = "https://api.modrinth.com"
	}
	if a.CurseForgeBaseURL == "" {
		a.CurseForgeBaseURL = "https://api.curseforge.com"
	}
	if a.MaxAttempts < 1 {
		a.MaxAttempts = defaultMaxAttempts
	}
	if a.RetryBaseDelay <= 0 {
		a.RetryBaseDelay = defaultRetryBase
	}
}

// doJSON 发出 JSON 请求；429 与 5xx 按指数退避重试，限流耗尽返回 ErrRateLimited。
func (a *APIClient) doJSON(ctx context.Context, method, rawURL string, headers map[string]string, body, out any) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("comp: 请求 %s 已取消: %w", rawURL, err)
	}
	a.applyDefaults()
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return fmt.Errorf("comp: 编码请求 %s 失败: %w", rawURL, err)
		}
	}
	for attempt := 0; attempt < a.MaxAttempts; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, rawURL, bytes.NewReader(payload))
		if err != nil {
			return fmt.Errorf("comp: 构造请求 %s 失败: %w", rawURL, err)
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "kusa")
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := a.HTTPClient.Do(req)
		if err != nil {
			return fmt.Errorf("comp: 请求 %s 失败: %w", rawURL, err)
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
		resp.Body.Close()
		if readErr != nil {
			return fmt.Errorf("comp: 读取 %s 响应失败: %w", rawURL, readErr)
		}
		switch {
		case resp.StatusCode == http.StatusTooManyRequests:
			if attempt == a.MaxAttempts-1 {
				return fmt.Errorf("comp: 请求 %s 被限流: %w", rawURL, ErrRateLimited)
			}
			if err := sleepContext(ctx, a.retryDelay(attempt, resp.Header.Get("Retry-After"))); err != nil {
				return fmt.Errorf("comp: 请求 %s 已取消: %w", rawURL, err)
			}
			continue
		case resp.StatusCode >= http.StatusInternalServerError:
			if attempt == a.MaxAttempts-1 {
				return fmt.Errorf("comp: 请求 %s 失败: HTTP %d: %s", rawURL, resp.StatusCode, bodySnippet(data))
			}
			if err := sleepContext(ctx, a.retryDelay(attempt, "")); err != nil {
				return fmt.Errorf("comp: 请求 %s 已取消: %w", rawURL, err)
			}
			continue
		case resp.StatusCode == http.StatusNotFound:
			return fmt.Errorf("comp: 请求 %s: %w", rawURL, ErrNotFound)
		case resp.StatusCode < 200 || resp.StatusCode >= 300:
			return fmt.Errorf("comp: 请求 %s 失败: HTTP %d: %s", rawURL, resp.StatusCode, bodySnippet(data))
		}
		if out != nil {
			if err := json.Unmarshal(data, out); err != nil {
				return fmt.Errorf("comp: 解析 %s 响应失败: %w", rawURL, err)
			}
		}
		return nil
	}
	return fmt.Errorf("comp: 请求 %s 重试耗尽: %w", rawURL, ErrRateLimited)
}

// retryDelay 计算本次退避时长，优先采用 Retry-After 秒数。
func (a *APIClient) retryDelay(attempt int, retryAfter string) time.Duration {
	if secs, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	return a.RetryBaseDelay << attempt
}

// sleepContext 等待指定时长，上下文取消时提前返回错误。
func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// bodySnippet 截取响应体前 200 字节用于错误信息。
func bodySnippet(data []byte) string {
	const limit = 200
	if len(data) > limit {
		data = data[:limit]
	}
	return strings.TrimSpace(string(data))
}

// joinURL 拼接基址与路径。
func joinURL(base, path string) string {
	return strings.TrimRight(base, "/") + path
}
