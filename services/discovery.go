package services

// 发现页编排：榜单 / 推荐歌单 / 每日推荐。
//
// 只做端点调用 + 短 TTL 内存缓存（默认 5 分钟），不落盘：这些是随时可变的
// 运营内容，持久化只会带来过期数据。缓存 key 用端点名（推荐歌单再带
// category_id），TTL 由注入的时钟判断，测试可在不睡觉的情况下验证命中/过期。

import (
	"context"
	"fmt"
	"sync"
	"time"

	"probe/api/everyday_recommend"
	"probe/api/playlistcard"
	"probe/api/rank_list"
	"probe/api/rankcatalog"
	"probe/api/top_playlist"
	"probe/apiutil"
	"probe/domain"
	"probe/store"
)

// defaultDiscoveryTTL 是发现页内容的默认缓存时长。
const defaultDiscoveryTTL = 5 * time.Minute

type discoveryEntry struct {
	expiresAt time.Time
	value     any
}

// DiscoveryService 是发现页编排入口。零值不可用，必须用 NewDiscovery。
type DiscoveryService struct {
	st     *store.Store
	client EndpointCaller
	now    func() time.Time
	ttl    time.Duration

	mu    sync.Mutex
	cache map[string]discoveryEntry
}

// NewDiscovery 构造发现页服务。now 为 nil 时用系统时钟（测试注入假时钟）。
func NewDiscovery(st *store.Store, client EndpointCaller, now func() time.Time) *DiscoveryService {
	if now == nil {
		now = time.Now
	}
	return &DiscoveryService{
		st:     st,
		client: client,
		now:    now,
		ttl:    defaultDiscoveryTTL,
		cache:  make(map[string]discoveryEntry),
	}
}

// SetTTL 调整缓存时长（<=0 表示禁用缓存）。
func (d *DiscoveryService) SetTTL(ttl time.Duration) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ttl = ttl
}

// ClearCache 清空内存缓存。
func (d *DiscoveryService) ClearCache() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cache = make(map[string]discoveryEntry)
}

func (d *DiscoveryService) ready() error {
	if d == nil || d.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if d.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// get 返回未过期的缓存值。
func (d *DiscoveryService) get(key string) (any, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	entry, ok := d.cache[key]
	if !ok || !d.now().Before(entry.expiresAt) {
		return nil, false
	}
	return entry.value, true
}

// put 写入缓存；ttl<=0 时不缓存。
func (d *DiscoveryService) put(key string, value any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ttl <= 0 {
		delete(d.cache, key)
		return
	}
	d.cache[key] = discoveryEntry{expiresAt: d.now().Add(d.ttl), value: value}
}

// Ranks 拉取榜单目录（rank_list），带 TTL 缓存。
func (d *DiscoveryService) Ranks(ctx context.Context) ([]rankcatalog.Rank, error) {
	if err := d.ready(); err != nil {
		return nil, err
	}
	const key = "rank_list"
	if v, ok := d.get(key); ok {
		if ranks, ok := v.([]rankcatalog.Rank); ok {
			return append([]rankcatalog.Rank(nil), ranks...), nil
		}
		return nil, fmt.Errorf("services: 榜单缓存类型异常")
	}
	id, err := d.identity()
	if err != nil {
		return nil, err
	}
	ranks, err := rank_list.Execute(ctx, d.client, id)
	if err != nil {
		return nil, err
	}
	d.put(key, ranks)
	return append([]rankcatalog.Rank(nil), ranks...), nil
}

// TopPlaylists 拉取指定分类的推荐歌单（top_playlist）。category_id 必须是
// 十进制字符串，由 api 层校验；非法值原样返回 input 错误，不缓存。
func (d *DiscoveryService) TopPlaylists(ctx context.Context, categoryID string) ([]playlistcard.PlaylistCard, error) {
	if err := d.ready(); err != nil {
		return nil, err
	}
	key := "top_playlist:" + categoryID
	if v, ok := d.get(key); ok {
		if cards, ok := v.([]playlistcard.PlaylistCard); ok {
			return append([]playlistcard.PlaylistCard(nil), cards...), nil
		}
		return nil, fmt.Errorf("services: 推荐歌单缓存类型异常")
	}
	id, err := d.identity()
	if err != nil {
		return nil, err
	}
	cards, err := top_playlist.Execute(ctx, d.client, id, top_playlist.Query{CategoryID: categoryID})
	if err != nil {
		return nil, err
	}
	d.put(key, cards)
	return append([]playlistcard.PlaylistCard(nil), cards...), nil
}

// DailyRecommendations 拉取每日推荐（everyday_recommend），带 TTL 缓存。
func (d *DiscoveryService) DailyRecommendations(ctx context.Context) (*everyday_recommend.DailyRecommendations, error) {
	if err := d.ready(); err != nil {
		return nil, err
	}
	const key = "everyday_recommend"
	if v, ok := d.get(key); ok {
		if daily, ok := v.(*everyday_recommend.DailyRecommendations); ok {
			return cloneDaily(daily), nil
		}
		return nil, fmt.Errorf("services: 每日推荐缓存类型异常")
	}
	id, err := d.identity()
	if err != nil {
		return nil, err
	}
	daily, err := everyday_recommend.Execute(ctx, d.client, id)
	if err != nil {
		return nil, err
	}
	d.put(key, daily)
	return cloneDaily(daily), nil
}

func (d *DiscoveryService) identity() (apiutil.Identity, error) {
	return Identity(d.st)
}

// cloneDaily 复制结构体与歌曲切片，避免调用方改动污染缓存。
func cloneDaily(in *everyday_recommend.DailyRecommendations) *everyday_recommend.DailyRecommendations {
	if in == nil {
		return nil
	}
	out := *in
	out.Songs = append([]domain.DiscoverySong(nil), in.Songs...)
	return &out
}
