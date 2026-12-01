package services

// 发现页「新歌」「新碟」编排：top_song / top_album。
//
// 两个端点都落在 DiscoveryService 上，与榜单/每日推荐共用同一份 TTL 缓存
// （默认 5 分钟）与同一条身份快照：都是随时可变的运营内容，不落盘。
//
// 依赖方向不变：services → api/domain，不 import ui。

import (
	"context"
	"fmt"

	"probe/api/top_album"
	"probe/api/top_song"
	"probe/apierr"
	"probe/domain"
)

// newAlbumRegionOrder 是固定地区顺序，对齐上游 top_album.rs:81-122 的
// BTreeMap 键序（chn/eur/jpn/kor 按字典序），也是 ExplorePage.qml:116-119
// 地区选择器的顺序。map 遍历无序，所以这里显式钉住。
var newAlbumRegionOrder = []string{"chn", "eur", "jpn", "kor"}

// NewAlbumCard 是新碟卡片的服务层视图（对应 top_album.AlbumCard）。
// ID 保持上游的十进制字符串形态，解析成数字是接线层的事。
type NewAlbumCard struct {
	ID          string
	Title       string
	Creator     string
	CoverURL    string
	SongCount   *uint64
	PublishedAt string
}

// NewAlbumRegion 是一个地区的新碟分组；Key 取 "chn"/"eur"/"jpn"/"kor"，
// 中文名属于界面文案，由 ui 层映射。
type NewAlbumRegion struct {
	Key   string
	Cards []NewAlbumCard
}

// TopNewSongs 拉新歌（top_song），带 TTL 缓存。
//
// 只保留 SongSummary（与 RankSongs/每日推荐同一口径）：队列与播放只需要
// 摘要，Metadata 里的音源档位由取址端点重新给。空 album_audio_id 的歌无法
// 取址，按首次出现去重时一并丢掉，避免点出必然失败的一行。
func (d *DiscoveryService) TopNewSongs(ctx context.Context) ([]domain.SearchSong, error) {
	if err := d.ready(); err != nil {
		return nil, err
	}
	const key = "top_song"
	if v, ok := d.get(key); ok {
		if songs, ok := v.([]domain.SearchSong); ok {
			return append([]domain.SearchSong(nil), songs...), nil
		}
		return nil, fmt.Errorf("services: 新歌缓存类型异常")
	}
	id, err := identityFromStore(d.st)
	if err != nil {
		return nil, err
	}
	res, apiErr := top_song.Execute(ctx, d.client, id)
	if apiErr != nil {
		return nil, apiErr
	}
	if res == nil {
		return nil, apierr.New(apierr.KindDecode, "新歌为空响应")
	}
	summaries := make([]domain.SongSummary, 0, len(res.Songs))
	for _, song := range res.Songs {
		summaries = append(summaries, song.SongSummary)
	}
	songs := discoverySongsFromSummaries(dedupeSongs(summaries))
	d.put(key, songs)
	return append([]domain.SearchSong(nil), songs...), nil
}

// TopNewAlbums 拉新碟（top_album），按 chn/eur/jpn/kor 固定顺序返回四个
// 地区分组；端点一次请求就返回全部地区（top_album.rs:1），本层不筛选地区。
// 某个地区为空时仍返回该分组（Cards 为空切片），界面据此显示「该地区暂无」。
func (d *DiscoveryService) TopNewAlbums(ctx context.Context) ([]NewAlbumRegion, error) {
	if err := d.ready(); err != nil {
		return nil, err
	}
	const key = "top_album"
	if v, ok := d.get(key); ok {
		if regions, ok := v.([]NewAlbumRegion); ok {
			return cloneNewAlbumRegions(regions), nil
		}
		return nil, fmt.Errorf("services: 新碟缓存类型异常")
	}
	id, err := identityFromStore(d.st)
	if err != nil {
		return nil, err
	}
	res, apiErr := top_album.Execute(ctx, d.client, id)
	if apiErr != nil {
		return nil, apiErr
	}
	if res == nil {
		return nil, apierr.New(apierr.KindDecode, "新碟为空响应")
	}
	regions := make([]NewAlbumRegion, 0, len(newAlbumRegionOrder))
	for _, region := range newAlbumRegionOrder {
		cards := res.Regions[region]
		out := make([]NewAlbumCard, 0, len(cards))
		for _, card := range cards {
			out = append(out, NewAlbumCard{
				ID:          card.ID,
				Title:       card.Title,
				Creator:     card.Creator,
				CoverURL:    card.CoverURL,
				SongCount:   card.SongCount,
				PublishedAt: card.PublishedAt,
			})
		}
		regions = append(regions, NewAlbumRegion{Key: region, Cards: out})
	}
	d.put(key, regions)
	return cloneNewAlbumRegions(regions), nil
}

// cloneNewAlbumRegions 复制分组与卡片切片，避免调用方改动污染缓存。
func cloneNewAlbumRegions(in []NewAlbumRegion) []NewAlbumRegion {
	out := make([]NewAlbumRegion, len(in))
	for i, region := range in {
		// make+copy 而不是 append(nil, …)：空地区也要是非 nil 空切片，
		// 否则调用方分不清「该地区没有新碟」与「字段缺失」。
		cards := make([]NewAlbumCard, len(region.Cards))
		copy(cards, region.Cards)
		out[i] = NewAlbumRegion{Key: region.Key, Cards: cards}
	}
	return out
}
