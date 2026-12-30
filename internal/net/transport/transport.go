// Package transport 构造带代理、HTTP 协议偏好与可选 DoH 的 HTTP 客户端。
//
// 它只依赖标准库与配置值，不认识 start.json；调用方把配置映射为 Options。
package transport

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Options 是构造 HTTP 客户端所需的网络设置。
type Options struct {
	// ProxyMode 是代理模式：system / none / custom。
	ProxyMode string
	// ProxyURL 是自定义代理地址（custom 模式必填）。
	ProxyURL string
	// ProxyUsername 与 ProxyPassword 是自定义代理认证信息（运行期传入，不落盘）。
	ProxyUsername string
	ProxyPassword string
	// HTTPProtocol 是 HTTP 协议偏好：auto / http1.1 / http2。
	HTTPProtocol string
	// DoH 表示通过 DNS over HTTPS 解析域名。
	DoH bool
	// DoHEndpoint 是 DoH JSON 端点；空时使用 https://dns.google/resolve。
	DoHEndpoint string
	// Timeout 是客户端整体超时；0 表示不设置。
	Timeout time.Duration
}

// DefaultDoHEndpoint 是默认的 DoH JSON 端点。
const DefaultDoHEndpoint = "https://dns.google/resolve"

// ProxyFunc 根据 Options 返回 Transport.Proxy 使用的代理函数。
func ProxyFunc(o Options) (func(*http.Request) (*url.URL, error), error) {
	switch o.ProxyMode {
	case "", "system":
		return http.ProxyFromEnvironment, nil
	case "none":
		return func(*http.Request) (*url.URL, error) { return nil, nil }, nil
	case "custom":
		u, err := url.Parse(strings.TrimSpace(o.ProxyURL))
		if err != nil || u.Host == "" {
			return nil, fmt.Errorf("transport: 自定义代理地址无效 %q", o.ProxyURL)
		}
		switch u.Scheme {
		case "http", "https", "socks5":
		default:
			return nil, fmt.Errorf("transport: 不支持的代理协议 %q", u.Scheme)
		}
		if o.ProxyUsername != "" {
			u.User = url.UserPassword(o.ProxyUsername, o.ProxyPassword)
		}
		return http.ProxyURL(u), nil
	default:
		return nil, fmt.Errorf("transport: 未知代理模式 %q", o.ProxyMode)
	}
}

// NewClient 构造 HTTP 客户端：应用代理、HTTP 协议偏好与 DoH。
func NewClient(o Options) (*http.Client, error) {
	proxy, err := ProxyFunc(o)
	if err != nil {
		return nil, err
	}
	tr := &http.Transport{
		Proxy:                 proxy,
		ForceAttemptHTTP2:     o.HTTPProtocol != "http1.1",
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	if o.HTTPProtocol == "http1.1" {
		// TLSNextProto 非 nil 且为空时禁用 HTTP/2。
		tr.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
	}
	if o.DoH {
		endpoint := strings.TrimSpace(o.DoHEndpoint)
		if endpoint == "" {
			endpoint = DefaultDoHEndpoint
		}
		// DoH 客户端自身使用普通拨号与同一代理，避免递归解析。
		dohClient := &http.Client{Transport: &http.Transport{Proxy: proxy}, Timeout: 10 * time.Second}
		resolver := &dohResolver{client: dohClient, endpoint: endpoint}
		dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
		tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return dialer.DialContext(ctx, network, addr)
			}
			if net.ParseIP(host) != nil {
				return dialer.DialContext(ctx, network, addr)
			}
			ips, err := resolver.LookupHost(ctx, host)
			if err != nil {
				return nil, err
			}
			var lastErr error
			for _, ip := range ips {
				conn, derr := dialer.DialContext(ctx, network, net.JoinHostPort(ip, port))
				if derr == nil {
					return conn, nil
				}
				lastErr = derr
			}
			if lastErr == nil {
				lastErr = fmt.Errorf("transport: 域名 %q 没有可用地址", host)
			}
			return nil, lastErr
		}
	}
	return &http.Client{Transport: tr, Timeout: o.Timeout}, nil
}

// dohResolver 通过 DNS over HTTPS JSON API 解析 A/AAAA 记录。
type dohResolver struct {
	client   *http.Client
	endpoint string
}

type dohResponse struct {
	Answer []struct {
		Type int    `json:"type"`
		Data string `json:"data"`
	} `json:"Answer"`
}

// LookupHost 返回域名对应的 IPv4/IPv6 地址列表（A 在前，AAAA 其次）。
func (r *dohResolver) LookupHost(ctx context.Context, host string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, qtype := range []string{"A", "AAAA"} {
		reqURL := r.endpoint + "?name=" + url.QueryEscape(host) + "&type=" + qtype
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
		if err != nil {
			return nil, fmt.Errorf("transport: 构造 DoH 请求失败: %w", err)
		}
		req.Header.Set("Accept", "application/dns-json")
		resp, err := r.client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("transport: DoH 查询 %s 失败: %w", host, err)
		}
		var body dohResponse
		decErr := json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("transport: DoH 查询 %s 返回 HTTP %d", host, resp.StatusCode)
		}
		if decErr != nil {
			return nil, fmt.Errorf("transport: 解析 DoH 响应失败: %w", decErr)
		}
		for _, ans := range body.Answer {
			ip := strings.TrimSpace(ans.Data)
			if net.ParseIP(ip) != nil && !seen[ip] {
				seen[ip] = true
				out = append(out, ip)
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("transport: DoH 未解析到 %s 的地址", host)
	}
	return out, nil
}
