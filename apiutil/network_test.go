package apiutil

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestValidDoHEndpoint(t *testing.T) {
	ok := []string{"https://cloudflare-dns.com/dns-query", "https://dns.google/resolve"}
	for _, e := range ok {
		if !validDoHEndpoint(e) {
			t.Errorf("%q 应有效", e)
		}
	}
	bad := []string{"", "http://insecure/dns", "ftp://x", "not a url"}
	for _, e := range bad {
		if validDoHEndpoint(e) {
			t.Errorf("%q 应无效", e)
		}
	}
}

func newTestDoH(t *testing.T, handler http.HandlerFunc) (*dohResolver, *httptest.Server) {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	r := &dohResolver{
		endpoint: srv.URL,
		client:   srv.Client(),
		now:      time.Now,
		cache:    make(map[string]dohCacheEntry),
	}
	return r, srv
}

func TestDoHResolverLookupAndCache(t *testing.T) {
	var aaaQueries int32
	r, _ := newTestDoH(t, func(w http.ResponseWriter, req *http.Request) {
		name := req.URL.Query().Get("name")
		qtype := req.URL.Query().Get("type")
		resp := map[string]any{"Status": 0}
		var answers []map[string]any
		switch qtype {
		case "A":
			answers = append(answers, map[string]any{"type": 1, "ttl": 300, "data": "1.2.3.4"})
		case "AAAA":
			atomic.AddInt32(&aaaQueries, 1)
			answers = append(answers, map[string]any{"type": 28, "ttl": 300, "data": "::1"})
		}
		_ = name
		resp["Answer"] = answers
		_ = json.NewEncoder(w).Encode(resp)
	})
	ips, err := r.LookupHost(context.Background(), "example.test")
	if err != nil {
		t.Fatal(err)
	}
	if len(ips) != 2 || ips[0] != "1.2.3.4" {
		t.Fatalf("ips=%v", ips)
	}
	// 第二次应命中缓存，不再发 AAAA 查询。
	before := atomic.LoadInt32(&aaaQueries)
	if _, err := r.LookupHost(context.Background(), "example.test"); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&aaaQueries) != before {
		t.Fatal("命中缓存时不应再次查询")
	}
}

func TestDoHResolverTTLExpiry(t *testing.T) {
	var queries int32
	r, _ := newTestDoH(t, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Query().Get("type") == "A" {
			atomic.AddInt32(&queries, 1)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Status": 0,
			"Answer": []map[string]any{{"type": 1, "ttl": 1, "data": "1.2.3.4"}},
		})
	})
	now := time.Now()
	r.now = func() time.Time { return now }
	if _, err := r.LookupHost(context.Background(), "x.test"); err != nil {
		t.Fatal(err)
	}
	first := atomic.LoadInt32(&queries)
	now = now.Add(2 * time.Second) // 超过 1s TTL
	if _, err := r.LookupHost(context.Background(), "x.test"); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&queries) <= first {
		t.Fatal("TTL 过期后应重新查询")
	}
}

func TestDoHResolverStatusError(t *testing.T) {
	r, _ := newTestDoH(t, func(w http.ResponseWriter, req *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"Status": 2})
	})
	if _, err := r.LookupHost(context.Background(), "bad.test"); err == nil {
		t.Fatal("Status!=0 应报错")
	}
}

func TestDoHResolverDialContext(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			conn.Close()
		}
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	r, _ := newTestDoH(t, func(w http.ResponseWriter, req *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Status": 0,
			"Answer": []map[string]any{{"type": 1, "ttl": 60, "data": "127.0.0.1"}},
		})
	})
	conn, err := r.DialContext(context.Background(), "tcp", "example.test:"+port)
	if err != nil {
		t.Fatalf("DoH 拨号失败: %v", err)
	}
	conn.Close()
	// IP 直连应绕过 DoH。
	conn2, err := r.DialContext(context.Background(), "tcp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatalf("IP 直拨失败: %v", err)
	}
	conn2.Close()
}

func TestReadSystemProxyEnv(t *testing.T) {
	// 清掉其它代理变量，确保 HTTPS_PROXY 是第一个命中的。
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("http_proxy", "")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:8080")
	if got, ok := ReadSystemProxy(); !ok || got != "http://127.0.0.1:8080" {
		t.Fatalf("ReadSystemProxy=%q ok=%v", got, ok)
	}
}

func TestLinuxSystemProxyGSettings(t *testing.T) {
	old := gsettingsGet
	defer func() { gsettingsGet = old }()
	vals := map[string]string{
		"org.gnome.system.proxy|mode":       "'manual'",
		"org.gnome.system.proxy.https|host": "127.0.0.1",
		"org.gnome.system.proxy.https|port": "7890",
		"org.gnome.system.proxy.http|host":  "127.0.0.1",
		"org.gnome.system.proxy.http|port":  "7891",
	}
	gsettingsGet = func(schema, key string) (string, bool) {
		v, ok := vals[schema+"|"+key]
		return v, ok
	}
	if got, ok := linuxSystemProxy(); !ok || got != "http://127.0.0.1:7890" {
		t.Fatalf("linuxSystemProxy=%q ok=%v", got, ok)
	}
	// mode=none → 不使用代理。
	vals["org.gnome.system.proxy|mode"] = "'none'"
	if _, ok := linuxSystemProxy(); ok {
		t.Fatal("mode=none 不应返回代理")
	}
}

func TestClientNetworkToggles(t *testing.T) {
	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	if c.DoHEnabled() {
		t.Fatal("默认 DoH 应关闭")
	}
	if !c.SetDoH(true) || !c.DoHEnabled() {
		t.Fatal("开启 DoH 失败")
	}
	if c.SetDoHEndpoint("http://insecure") {
		t.Fatal("非法 DoH 端点应被拒绝")
	}
	if !c.SetDoHEndpoint("https://dns.google/resolve") {
		t.Fatal("合法 DoH 端点应被接受")
	}
	if !c.SetDoH(false) || c.DoHEnabled() {
		t.Fatal("关闭 DoH 失败")
	}
	if !c.SetSystemProxy(true) || !c.SystemProxyEnabled() {
		t.Fatal("开启系统代理失败")
	}
	if !c.SetSystemProxy(false) || c.SystemProxyEnabled() {
		t.Fatal("关闭系统代理失败")
	}
}
