package apiutil

// 可选 DoH（DNS over HTTPS）解析：对齐上游 b46fd2f services/network/DohResolver
// 的「显式 DoH 不回退系统 DNS」语义（DohResolver.h:13）。这里用 DoH JSON API
// （RFC 8484 的 ?name=&type= 形式，Cloudflare/Google 均支持），带 TTL 缓存。
//
// 诚实降级：上游支持 ECH、多端点、代理路由与并发去重；本实现只做 A/AAAA 解析 +
// 有界 TTL 缓存，不做 ECH。DoH 查询本身用系统 DNS 引导（bootstrap），避免递归。

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	defaultDoHEndpoint = "https://cloudflare-dns.com/dns-query"
	dohQueryTimeout    = 5 * time.Second
	dohMaxBodyBytes    = 64 * 1024
	dohDefaultTTL      = 60 * time.Second
	dohMaxTTL          = 300 * time.Second
	dohMaxCacheEntries = 512
)

// dohResolver 是带 TTL 缓存的最小 DoH 解析器。
type dohResolver struct {
	endpoint string
	client   *http.Client
	now      func() time.Time

	mu    sync.Mutex
	cache map[string]dohCacheEntry
}

type dohCacheEntry struct {
	ips     []string
	expires time.Time
}

type dohResponse struct {
	Status int `json:"Status"`
	Answer []struct {
		Type int    `json:"type"`
		TTL  int    `json:"ttl"`
		Data string `json:"data"`
	} `json:"Answer"`
}

// validDoHEndpoint 只接受 https 且带 host 的端点。
func validDoHEndpoint(endpoint string) bool {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	return err == nil && u.Scheme == "https" && u.Host != ""
}

func newDoHResolver(endpoint string) *dohResolver {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" || !validDoHEndpoint(endpoint) {
		endpoint = defaultDoHEndpoint
	}
	return &dohResolver{
		endpoint: endpoint,
		// DoH 引导用独立 client（系统 DNS），不带自定义 DialContext，避免递归。
		client: &http.Client{Timeout: dohQueryTimeout},
		now:    time.Now,
		cache:  make(map[string]dohCacheEntry),
	}
}

// LookupHost 返回 host 的 A/AAAA 地址；命中未过期缓存直接返回。
func (r *dohResolver) LookupHost(ctx context.Context, host string) ([]string, error) {
	if ip := net.ParseIP(host); ip != nil {
		return []string{host}, nil
	}
	r.mu.Lock()
	if entry, ok := r.cache[host]; ok && r.now().Before(entry.expires) {
		ips := append([]string(nil), entry.ips...)
		r.mu.Unlock()
		return ips, nil
	}
	r.mu.Unlock()

	var ips []string
	var lastErr error
	ttl := time.Duration(0)
	for _, qtype := range []string{"A", "AAAA"} {
		found, entryTTL, err := r.query(ctx, host, qtype)
		if err != nil {
			lastErr = err
			continue
		}
		ips = append(ips, found...)
		if entryTTL > ttl {
			ttl = entryTTL
		}
	}
	if len(ips) == 0 {
		if lastErr != nil {
			return nil, errors.New("DoH 解析失败")
		}
		return nil, errors.New("DoH 无解析结果")
	}
	if ttl <= 0 || ttl > dohMaxTTL {
		ttl = dohDefaultTTL
	}
	r.store(host, ips, ttl)
	return ips, nil
}

func (r *dohResolver) store(host string, ips []string, ttl time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.cache) >= dohMaxCacheEntries {
		// 简单淘汰：清空过期项；仍满则整体清空（有界、不无限增长）。
		now := r.now()
		for k, v := range r.cache {
			if !now.Before(v.expires) {
				delete(r.cache, k)
			}
		}
		if len(r.cache) >= dohMaxCacheEntries {
			r.cache = make(map[string]dohCacheEntry)
		}
	}
	r.cache[host] = dohCacheEntry{ips: append([]string(nil), ips...), expires: r.now().Add(ttl)}
}

func (r *dohResolver) query(ctx context.Context, host, qtype string) ([]string, time.Duration, error) {
	u, err := url.Parse(r.endpoint)
	if err != nil {
		return nil, 0, err
	}
	q := u.Query()
	q.Set("name", host)
	q.Set("type", qtype)
	u.RawQuery = q.Encode()
	u.Fragment = ""

	reqCtx, cancel := context.WithTimeout(ctx, dohQueryTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, 0, errors.New("DoH 查询装配失败")
	}
	req.Header.Set("Accept", "application/dns-json")
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, 0, errors.New("DoH 查询失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, 0, errors.New("DoH 查询失败")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, dohMaxBodyBytes))
	if err != nil {
		return nil, 0, errors.New("DoH 读取失败")
	}
	var parsed dohResponse
	if json.Unmarshal(body, &parsed) != nil || parsed.Status != 0 {
		return nil, 0, errors.New("DoH 响应无效")
	}
	wantType := 1
	expectV6 := false
	if qtype == "AAAA" {
		wantType = 28
		expectV6 = true
	}
	var ips []string
	var ttl time.Duration
	for _, ans := range parsed.Answer {
		if ans.Type != wantType {
			continue
		}
		ip := net.ParseIP(strings.TrimSpace(ans.Data))
		if ip == nil || (expectV6 && ip.To4() != nil) {
			continue
		}
		ips = append(ips, ip.String())
		if ans.TTL > 0 {
			cand := time.Duration(ans.TTL) * time.Second
			if ttl == 0 || cand < ttl {
				ttl = cand
			}
		}
	}
	return ips, ttl, nil
}

// DialContext 先用 DoH 解析主机名，再逐个 IP 拨号；IP 直连时直接交给系统拨号器。
func (r *dohResolver) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}
	if ip := net.ParseIP(host); ip != nil {
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}
	ips, err := r.LookupHost(ctx, host)
	if err != nil {
		return nil, err
	}
	var lastErr error
	dialer := &net.Dialer{}
	for _, ip := range ips {
		conn, derr := dialer.DialContext(ctx, network, net.JoinHostPort(ip, port))
		if derr == nil {
			return conn, nil
		}
		lastErr = derr
	}
	if lastErr == nil {
		lastErr = errors.New("DoH 无法连接目标")
	}
	return nil, lastErr
}
