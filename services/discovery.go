package services

// 发现页编排：榜单 / 推荐歌单 / 每日推荐。
//
// 只做端点调用 + 短 TTL 内存缓存（默认 5 分钟），不落盘：这些是随时可变的
// 运营内容，持久化只会带来过期数据。缓存 key 用端点名（推荐歌单再带
// category_id），TTL 由注入的时钟判断，测试可在不睡觉的情况下验证命中/过期。

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"probe/api/everyday_history"
	"probe/api/everyday_more"
	"probe/api/everyday_recommend"
	"probe/api/playlist_detail"
	"probe/api/playlist_track_all"
	"probe/api/playlistcard"
	"probe/api/rank_audio"
	"probe/api/rank_list"
	"probe/api/rankcatalog"
	"probe/api/top_playlist"
	"probe/apierr"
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
	id, err := identityFromStore(d.st)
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
	id, err := identityFromStore(d.st)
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
	id, err := identityFromStore(d.st)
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

// DailyHistory 拉每日推荐的历史日期目录（everyday_history list），带 TTL 缓存。
// 返回的目录里含今天的日期；界面可选择其中任意一天回看当日曲目。
func (d *DiscoveryService) DailyHistory(ctx context.Context) ([]everyday_history.Day, error) {
	if err := d.ready(); err != nil {
		return nil, err
	}
	const key = "everyday_history"
	if v, ok := d.get(key); ok {
		if days, ok := v.([]everyday_history.Day); ok {
			return append([]everyday_history.Day(nil), days...), nil
		}
		return nil, fmt.Errorf("services: 历史日推缓存类型异常")
	}
	id, err := identityFromStore(d.st)
	if err != nil {
		return nil, err
	}
	history, err := everyday_history.Execute(ctx, d.client, id, everyday_history.Query{Mode: everyday_history.ModeList})
	if err != nil {
		return nil, err
	}
	days := []everyday_history.Day{}
	if history != nil {
		days = history.Days
	}
	d.put(key, days)
	return append([]everyday_history.Day(nil), days...), nil
}

// DailyHistorySongs 拉某一历史日期的曲目（everyday_history song）。不缓存：
// 历史某天的曲目集合是稳定事实，但按月回看的次数很低，缓存收益不值得引入过期语义。
func (d *DiscoveryService) DailyHistorySongs(ctx context.Context, historyName, date string) ([]domain.SearchSong, error) {
	if err := d.ready(); err != nil {
		return nil, err
	}
	id, err := identityFromStore(d.st)
	if err != nil {
		return nil, err
	}
	history, err := everyday_history.Execute(ctx, d.client, id, everyday_history.Query{
		Mode: everyday_history.ModeSong, HistoryName: historyName, Date: date,
	})
	if err != nil {
		return nil, err
	}
	if history == nil {
		return nil, apierr.New(apierr.KindDecode, "历史日推为空响应")
	}
	return discoverySongs(history.Songs), nil
}

// DailyMore 追加一批当日推荐（everyday_more）。不缓存：追加语义要求每次取新一批。
func (d *DiscoveryService) DailyMore(ctx context.Context) ([]domain.SearchSong, error) {
	if err := d.ready(); err != nil {
		return nil, err
	}
	id, err := identityFromStore(d.st)
	if err != nil {
		return nil, err
	}
	more, err := everyday_more.Execute(ctx, d.client, id)
	if err != nil {
		return nil, err
	}
	if more == nil {
		return nil, apierr.New(apierr.KindDecode, "日推追加为空响应")
	}
	return discoverySongs(more.Songs), nil
}

// 公开歌单曲目的分页参数。playlist_track_all 的 PageSize 上限是 200
// （playlist_track_all.rs:134-140）。
const (
	discoveryPublicTrackSize  = 200
	discoveryPublicTrackPages = 50
)

// RankSongs 拉取榜单曲目（rank_audio）。上游 Query 只有 rank_id，body 里
// pagesize 固定 100、page 固定 1（rank_audio.rs:407-427），因此这里不做
// 分页循环：一次请求，拿到什么返回什么。不做缓存：榜单随时变动。
func (d *DiscoveryService) RankSongs(ctx context.Context, rankID uint64) ([]domain.SearchSong, error) {
	if err := d.ready(); err != nil {
		return nil, err
	}
	id, err := identityFromStore(d.st)
	if err != nil {
		return nil, err
	}
	res, apiErr := rank_audio.Execute(ctx, d.client, id, rank_audio.Query{RankID: rankID})
	if apiErr != nil {
		return nil, apiErr
	}
	if res == nil {
		return nil, apierr.New(apierr.KindDecode, "榜单曲目为空响应")
	}
	return discoverySongs(res.Songs), nil
}

// PublicPlaylistTracks 拉推荐歌单（卡片 ID = global_collection_id）的曲目。
//
// 两跳，对齐上游 PlaylistDetailContext.cpp:417-430 的 resolveSource：
//  1. playlist_detail{global_ids:[卡片ID]} 拿详情；
//  2. 用详情里的 creator_global_id（空则 global_id）调 playlist_track_all 取曲目。
//
// 不能直接把卡片 ID 喂给 playlist_track_all：上游明确优先 creator_global_id，
// 两者在公开歌单上可能不同（playlist_detail.rs:120、PlaylistDetailContext.cpp:417-419）。
// 账号自己的云歌单走 cloud_list_id + playlist_track_all_new（UserPlaylistModel.cpp:251），
// 这里没有 cloud_list_id，按上游语义报可执行错误，不静默拿公开端点凑数。
func (d *DiscoveryService) PublicPlaylistTracks(ctx context.Context, cardID string) ([]domain.SearchSong, error) {
	if err := d.ready(); err != nil {
		return nil, err
	}
	cardID = strings.TrimSpace(cardID)
	if cardID == "" {
		return nil, apierr.New(apierr.KindInput, "公开歌单标识无效")
	}
	id, err := identityFromStore(d.st)
	if err != nil {
		return nil, err
	}

	details, apiErr := playlist_detail.Execute(ctx, d.client, id, playlist_detail.Query{
		GlobalIDs: []string{cardID},
	})
	if apiErr != nil {
		return nil, apiErr
	}
	if len(details) == 0 {
		return nil, apierr.New(apierr.KindBusiness, "未找到此歌单")
	}
	detail := details[0]
	// 账号自己的歌单：公开端点与云端点语义不同（UserPlaylistModel.cpp:251-252）。
	if detail.CreatorID != nil && *detail.CreatorID != 0 && *detail.CreatorID == id.UserID {
		return nil, apierr.New(apierr.KindInput, "这是你账号下的歌单：请到「我的」里打开")
	}
	globalID := cardID
	if detail.CreatorGlobalID != nil && strings.TrimSpace(*detail.CreatorGlobalID) != "" {
		globalID = strings.TrimSpace(*detail.CreatorGlobalID)
	} else if strings.TrimSpace(detail.GlobalID) != "" {
		globalID = strings.TrimSpace(detail.GlobalID)
	}

	var tracks []domain.SongSummary
	var total *uint64
	for page := uint32(1); page <= discoveryPublicTrackPages; page++ {
		res, apiErr := playlist_track_all.Execute(ctx, d.client, id, playlist_track_all.Query{
			GlobalID: globalID, Page: page, PageSize: discoveryPublicTrackSize,
		})
		if apiErr != nil {
			return nil, apiErr
		}
		if res == nil {
			break
		}
		total = res.Total
		for _, track := range res.Items {
			summary := track.Song
			summary.HasAccompaniment = track.Metadata.HasAccompaniment
			tracks = append(tracks, summary)
		}
		if len(res.Items) == 0 {
			break
		}
		if total != nil && uint64(len(tracks)) >= *total {
			break
		}
	}
	// 与云歌单曲目同一口径：丢弃空 ID、按首次出现去重，避免重复点击同一首。
	return discoverySongsFromSummaries(dedupeSongs(tracks)), nil
}

// discoverySongs 把发现页曲目 DTO 映射成队列/列表通用的 SearchSong。
func discoverySongs(in []domain.DiscoverySong) []domain.SearchSong {
	out := make([]domain.SearchSong, 0, len(in))
	for _, song := range in {
		summary := song.SongSummary
		summary.HasAccompaniment = song.Metadata.HasAccompaniment
		out = append(out, domain.SearchSong{SongSummary: summary})
	}
	return out
}

// discoverySongsFromSummaries 把歌单曲目摘要映射成 SearchSong。
func discoverySongsFromSummaries(in []domain.SongSummary) []domain.SearchSong {
	out := make([]domain.SearchSong, 0, len(in))
	for _, song := range in {
		out = append(out, SongFromSummary(song))
	}
	return out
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
