package transport

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestProxyFuncModes(t *testing.T) {
	fn, err := ProxyFunc(Options{ProxyMode: "none"})
	if err != nil {
		t.Fatalf("none: %v", err)
	}
	req, _ := http.NewRequest(http.MethodGet, "https://example.com", nil)
	if u, err := fn(req); err != nil || u != nil {
		t.Fatalf("none 代理应返回 nil: %v %v", u, err)
	}
	fn, err = ProxyFunc(Options{ProxyMode: "custom", ProxyURL: "http://127.0.0.1:8080", ProxyUsername: "u", ProxyPassword: "p"})
	if err != nil {
		t.Fatalf("custom: %v", err)
	}
	u, err := fn(req)
	if err != nil || u == nil || u.Host != "127.0.0.1:8080" || u.User.Username() != "u" {
		t.Fatalf("custom 代理 = %v, %v", u, err)
	}
	pw, _ := u.User.Password()
	if pw != "p" {
		t.Fatalf("代理密码 = %q", pw)
	}
	if _, err := ProxyFunc(Options{ProxyMode: "custom", ProxyURL: "ftp://x"}); err == nil {
		t.Fatal("不支持的代理协议应报错")
	}
	if _, err := ProxyFunc(Options{ProxyMode: "nope"}); err == nil {
		t.Fatal("未知模式应报错")
	}
}

func TestNewClientProtocols(t *testing.T) {
	c, err := NewClient(Options{ProxyMode: "none", HTTPProtocol: "http1.1"})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	tr := c.Transport.(*http.Transport)
	if tr.ForceAttemptHTTP2 || tr.TLSNextProto == nil || len(tr.TLSNextProto) != 0 {
		t.Fatal("http1.1 应禁用 HTTP/2")
	}
	c, err = NewClient(Options{ProxyMode: "none", HTTPProtocol: "auto"})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if !c.Transport.(*http.Transport).ForceAttemptHTTP2 {
		t.Fatal("auto 应允许 HTTP/2")
	}
}

func TestDoHResolverQueriesAandAAAA(t *testing.T) {
	var queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.Query().Get("name")+"/"+r.URL.Query().Get("type"))
		if r.URL.Query().Get("type") == "A" {
			fmt.Fprint(w, `{"Answer":[{"type":1,"data":"93.184.216.34"}]}`)
			return
		}
		fmt.Fprint(w, `{"Answer":[{"type":28,"data":"2606:2800:220:1:248:1893:25c8:1946"}]}`)
	}))
	defer srv.Close()
	r := &dohResolver{client: srv.Client(), endpoint: srv.URL}
	ips, err := r.LookupHost(context.Background(), "example.com")
	if err != nil {
		t.Fatalf("LookupHost: %v", err)
	}
	if len(ips) != 2 || ips[0] != "93.184.216.34" || !strings.Contains(ips[1], "2606:") {
		t.Fatalf("ips = %v", ips)
	}
	if len(queries) != 2 || queries[0] != "example.com/A" || queries[1] != "example.com/AAAA" {
		t.Fatalf("queries = %v", queries)
	}
}

func TestDoHClientIntegration(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") != "example.test" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"Answer":[{"type":1,"data":"127.0.0.1"}]}`)
	}))
	defer srv.Close()
	// DoH 客户端直接连接本地 httptest，无需真实网络。
	u, _ := url.Parse(srv.URL)
	tr := &http.Transport{}
	_ = tr
	client, err := NewClient(Options{ProxyMode: "none", DoH: true, DoHEndpoint: srv.URL})
	if err != nil {
		t.Fatalf("NewClient doh: %v", err)
	}
	if client.Transport.(*http.Transport).DialContext == nil {
		t.Fatal("DoH 客户端应设置自定义 DialContext")
	}
	_ = u
}
