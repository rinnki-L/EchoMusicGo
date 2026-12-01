package ui

// 封面缓存：按 URL 缓存 Bitmap，后台下载 + 解码，失败静默退化为占位。
// View 每帧只查缓存，缓存未命中时最多起一次下载，不会每帧重复请求。
//
// 凭证纪律：日志里不写 URL（封面 URL 可能带签名参数），只写原因。

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	coverMaxSide   = 256 // 缩略图最大边，够播放栏和卡片用
	coverMaxBytes  = 8 << 20
	coverCacheSize = 240
	// coverRetryAfter：失败封面在这段时间内不再重试。没有它，占位封面会
	// 每帧 request 一次、失败后立刻重绘再请求，404/403 的封面能把请求放大到
	// 每秒上百次（阶段三真机验收时实测到过一次）。
	coverRetryAfter = 5 * time.Minute
)

type coverEntry struct {
	bitmap *ui.Bitmap
	// accent 是解码时算一次的主色（见 covercolor.go），界面用它做背景氛围；
	// 灰/纯色封面没有可用主色时 hasAccent 为 false，调用方回退主题 accent。
	accent    ui.Color
	hasAccent bool
}

type coverCache struct {
	mu      sync.Mutex
	bitmaps map[string]*coverEntry
	order   []string // 插入顺序，用于简单淘汰
	loading map[string]struct{}
	failed  map[string]time.Time // 失败退避，见 coverRetryAfter

	fetch  func(ctx context.Context, url string) ([]byte, error)
	update func(func())
}

func newCoverCache(fetch func(ctx context.Context, url string) ([]byte, error), update func(func())) *coverCache {
	if fetch == nil {
		fetch = httpFetch
	}
	if update == nil {
		update = func(fn func()) { fn() }
	}
	return &coverCache{
		bitmaps: make(map[string]*coverEntry),
		loading: make(map[string]struct{}),
		failed:  make(map[string]time.Time),
		fetch:   fetch,
		update:  update,
	}
}

// get 只读缓存；未命中返回 nil（调用方显示占位）。
func (cc *coverCache) get(url string) *ui.Bitmap {
	if cc == nil || url == "" {
		return nil
	}
	cc.mu.Lock()
	defer cc.mu.Unlock()
	if entry := cc.bitmaps[url]; entry != nil {
		return entry.bitmap
	}
	return nil
}

// accent 返回这张封面解码时算出的主色；没有可用主色时 ok 为 false。
func (cc *coverCache) accent(url string) (ui.Color, bool) {
	if cc == nil || url == "" {
		return ui.Color{}, false
	}
	cc.mu.Lock()
	defer cc.mu.Unlock()
	entry := cc.bitmaps[url]
	if entry == nil || !entry.hasAccent {
		return ui.Color{}, false
	}
	return entry.accent, true
}

// request 在缓存未命中且未在下载时启动一次后台加载。可从 View 调用：
// 只做 map 查询 + 起 goroutine，不同步下载。
func (cc *coverCache) request(url string) {
	if cc == nil || url == "" {
		return
	}
	cc.mu.Lock()
	if _, ok := cc.bitmaps[url]; ok {
		cc.mu.Unlock()
		return
	}
	if _, ok := cc.loading[url]; ok {
		cc.mu.Unlock()
		return
	}
	if at, ok := cc.failed[url]; ok {
		if time.Since(at) < coverRetryAfter {
			cc.mu.Unlock()
			return
		}
		delete(cc.failed, url)
	}
	cc.loading[url] = struct{}{}
	cc.mu.Unlock()

	go func() {
		cc.load(context.Background(), url)
		cc.update(func() {})
	}()
}

// load 同步下载并解码，成功后写缓存。测试直接调用它，不碰网络。
func (cc *coverCache) load(ctx context.Context, url string) {
	data, err := cc.fetch(ctx, url)
	if err != nil {
		cc.fail(url)
		log.Printf("ui: 封面加载失败: %v", err)
		return
	}
	bm, err := ui.DecodeBitmapScaled(data, coverMaxSide)
	if err != nil {
		cc.fail(url)
		log.Printf("ui: 封面解码失败: %v", err)
		return
	}
	// 主色只在解码成功后算一次，随缓存条目一起存（灰封面/不支持的格式
	// 返回 ok=false，不影响封面显示）。
	accent, hasAccent := dominantColor(data)
	cc.mu.Lock()
	delete(cc.loading, url)
	delete(cc.failed, url)
	cc.bitmaps[url] = &coverEntry{bitmap: bm, accent: accent, hasAccent: hasAccent}
	cc.order = append(cc.order, url)
	for len(cc.order) > coverCacheSize {
		old := cc.order[0]
		cc.order = cc.order[1:]
		if old != url {
			delete(cc.bitmaps, old)
		}
	}
	cc.mu.Unlock()
}

// fail 记录一次失败并退避 coverRetryAfter；失败表超过缓存容量就整体清空，
// 保证内存有界（清空后最坏也只是再各试一次）。
func (cc *coverCache) fail(url string) {
	cc.mu.Lock()
	delete(cc.loading, url)
	if len(cc.failed) >= coverCacheSize {
		cc.failed = make(map[string]time.Time)
	}
	cc.failed[url] = time.Now()
	cc.mu.Unlock()
}

// coverHTTPClient 限制单次封面下载，避免后台 goroutine 永久挂住。
var coverHTTPClient = &http.Client{Timeout: 15 * time.Second}

// httpFetch 是缺省的封面下载器：带 8 MiB 上限，错误只给状态码/原因。
func httpFetch(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("请求构造失败")
	}
	resp, err := coverHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("网络请求失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("封面 HTTP 状态 %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, coverMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取封面失败")
	}
	if len(data) > coverMaxBytes {
		return nil, fmt.Errorf("封面超过 %d MiB", coverMaxBytes>>20)
	}
	return data, nil
}
