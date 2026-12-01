package services

// 发现页补充区块的编排：home_discover / everyday_style_recommend / top_ip，
// 以及排行榜的推荐顺序合并（rank_top + rank_list）。
//
// 与 discovery.go 分开：这一轮只新增方法，不改已有的 Ranks / TopPlaylists /
// DailyRecommendations 语义（那些方法另有接线方在用）。刻意不缓存三个新
// 区块：home_discover 的「换一批」、everyday_style_recommend 的标签切换都
// 要求每次拿到新内容，与 RankSongs 的取舍一致（见 discovery.go 注释）；
// 只有 top_ip 与排行榜合并结果沿用发现页的 TTL 缓存。
//
// 依赖方向不变：services → api/domain，不 import ui。

import (
	"context"
	"fmt"

	"probe/api/everyday_style_recommend"
	"probe/api/home_discover"
	"probe/api/playlistcard"
	"probe/api/rank_list"
	"probe/api/rank_top"
	"probe/api/rankcatalog"
	"probe/api/top_ip"
	"probe/apierr"
	"probe/domain"
)

// homeDiscoverDefaultPageSize 对齐上游 DiscoveryService.cpp:406 的
// discoverRecommendations(4)，也是 module/home_discover.rs:31-39 的默认 pagesize。
const homeDiscoverDefaultPageSize uint32 = 4

// HomeRecommendations 拉一批「为你推荐」歌曲（home_discover）。
//
// pageSize 传 0 用上游默认 4。逐条对齐上游 DiscoveryService::discoverRows
// （:423-435）：丢掉空 ID，并按 ID 首次出现去重；非 song 的 item 由 api 层
// 留在 UnmappedItems，不进列表。跨批次的去重是调用方的事（上游 m_discoverKeys
// 在 append 时保留、replace 时清空），服务层只保证单批干净。
//
// 匿名可用：上游走 AuthenticationMode::DeviceOnly，body 里 userid 取当前身份
// （未登录即 0），服务端给空列表时由界面空态解释。
func (d *DiscoveryService) HomeRecommendations(ctx context.Context, pageSize uint32) ([]domain.SearchSong, error) {
	if err := d.ready(); err != nil {
		return nil, err
	}
	if pageSize == 0 {
		pageSize = homeDiscoverDefaultPageSize
	}
	id, err := identityFromStore(d.st)
	if err != nil {
		return nil, err
	}
	res, apiErr := home_discover.Execute(ctx, d.client, id, home_discover.Query{PageSize: pageSize})
	if apiErr != nil {
		return nil, apiErr
	}
	if res == nil {
		return nil, apierr.New(apierr.KindDecode, "为你推荐为空响应")
	}
	summaries := make([]domain.SongSummary, 0, len(res.Items))
	for _, item := range res.Items {
		summaries = append(summaries, item.Song.SongSummary)
	}
	return discoverySongsFromSummaries(dedupeSongs(summaries)), nil
}

// StyleGroup 是一个风格标签分组（上游 tag_info 的一项）。
type StyleGroup struct {
	Name string
	Tags []StyleTag
}

// StyleTag 是一个可选风格标签；Default 对应上游 tag 的 default==1，
// 只在首次加载时用来建立默认选择（DiscoveryService.cpp:517-523）。
type StyleTag struct {
	ID      string
	Name    string
	Default bool
}

// StylePage 是一次风格推荐的结果：歌曲 + 可选标签分组。
type StylePage struct {
	Songs  []domain.SearchSong
	Groups []StyleGroup
}

// StyleRecommendations 拉风格推荐（everyday_style_recommend）。
//
// tagIDs 为空时取服务端的默认推荐（首次进入即如此，DiscoveryService.cpp:382）；
// 界面改动标签后把当前选择传进来重拉（DiscoveryService::toggleTag，:719-732）。
// 标签合法性（长度 / 字符集 / 数量上限）由 api 层校验，非法值原样报 input 错误。
func (d *DiscoveryService) StyleRecommendations(ctx context.Context, tagIDs []string) (*StylePage, error) {
	if err := d.ready(); err != nil {
		return nil, err
	}
	id, err := identityFromStore(d.st)
	if err != nil {
		return nil, err
	}
	res, apiErr := everyday_style_recommend.Execute(ctx, d.client, id,
		everyday_style_recommend.Query{TagIDs: tagIDs})
	if apiErr != nil {
		return nil, apiErr
	}
	if res == nil {
		return nil, apierr.New(apierr.KindDecode, "风格推荐为空响应")
	}
	groups := make([]StyleGroup, 0, len(res.Groups))
	for _, group := range res.Groups {
		tags := make([]StyleTag, 0, len(group.Child))
		for _, tag := range group.Child {
			tags = append(tags, StyleTag{
				ID:      tag.ID,
				Name:    tag.Name,
				Default: tag.Selected != nil && *tag.Selected == 1,
			})
		}
		groups = append(groups, StyleGroup{Name: group.Name, Tags: tags})
	}
	summaries := make([]domain.SongSummary, 0, len(res.Songs))
	for _, song := range res.Songs {
		summaries = append(summaries, song.SongSummary)
	}
	return &StylePage{
		Songs:  discoverySongsFromSummaries(dedupeSongs(summaries)),
		Groups: groups,
	}, nil
}

// EditorPlaylists 拉编辑精选歌单（top_ip，router=musicadservice），带 TTL 缓存。
// 卡片 DTO 与 top_playlist 同构（playlistcard.PlaylistCard），界面复用地打开
// 公开歌单详情（PublicPlaylistTracks 的两跳链）。
func (d *DiscoveryService) EditorPlaylists(ctx context.Context) ([]playlistcard.PlaylistCard, error) {
	if err := d.ready(); err != nil {
		return nil, err
	}
	const key = "top_ip"
	if v, ok := d.get(key); ok {
		if cards, ok := v.([]playlistcard.PlaylistCard); ok {
			return append([]playlistcard.PlaylistCard(nil), cards...), nil
		}
		return nil, fmt.Errorf("services: 编辑精选缓存类型异常")
	}
	id, err := identityFromStore(d.st)
	if err != nil {
		return nil, err
	}
	cards, apiErr := top_ip.Execute(ctx, d.client, id)
	if apiErr != nil {
		return nil, apiErr
	}
	d.put(key, cards)
	return append([]playlistcard.PlaylistCard(nil), cards...), nil
}

// MergedRanks 拉排行榜，按「推荐顺序」（rank_top）排列并用完整目录
// （rank_list）补齐字段，最后追加目录里多出来的榜单。
//
// 对齐上游 DiscoveryService::mergeRanks（:657-700）与 recommendedRanks：
// 上游的推荐成员与顺序只认 rank_top，rank_list 只提供标题/封面/简介等明细
// 和未被推荐的余量。两者都是 GET，顺序请求；结果沿用发现页 TTL 缓存。
//
// rank_top 失败时退回 rank_list 目录（上游 failed() 同样保留目录可用，
// 只是该 part 记为错误态）；rank_list 失败才向上报错，且不写缓存。
func (d *DiscoveryService) MergedRanks(ctx context.Context) ([]rankcatalog.Rank, error) {
	if err := d.ready(); err != nil {
		return nil, err
	}
	const key = "rank_top+rank_list"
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
	catalog, err := rank_list.Execute(ctx, d.client, id)
	if err != nil {
		return nil, err
	}
	top, topErr := rank_top.Execute(ctx, d.client, id)
	if topErr != nil {
		// 降级：只给目录，不缓存，下次刷新会再试推荐顺序。
		return append([]rankcatalog.Rank(nil), catalog...), nil
	}
	merged := mergeRanks(top, catalog)
	d.put(key, merged)
	return append([]rankcatalog.Rank(nil), merged...), nil
}

// mergeRanks 合并推荐榜与完整目录；纯函数，便于表驱动测试。
//
// 与上游逐点对齐：先按 rank_top 顺序输出（同 ID 只保留首次出现），用
// rank_list 同 ID 条目补空字段（published_at 例外：目录给出非空值就覆盖）；
// 再追加 rank_list 里未被推荐的榜单。没有 ID 的条目按原样保留、不参与去重
// （上游只在 `rank["id"].isDouble()` 时去重）。
func mergeRanks(top, catalog []rankcatalog.Rank) []rankcatalog.Rank {
	out := make([]rankcatalog.Rank, 0, len(top)+len(catalog))
	seen := make(map[uint64]struct{}, len(top))
	byID := make(map[uint64]rankcatalog.Rank, len(catalog))
	for _, rank := range catalog {
		if rank.ID != nil {
			byID[*rank.ID] = rank
		}
	}
	for _, rank := range top {
		if rank.ID != nil {
			if _, duplicate := seen[*rank.ID]; duplicate {
				continue
			}
			if detail, ok := byID[*rank.ID]; ok {
				rank = fillRank(rank, detail)
			}
			seen[*rank.ID] = struct{}{}
		}
		out = append(out, rank)
	}
	for _, rank := range catalog {
		if rank.ID != nil {
			if _, duplicate := seen[*rank.ID]; duplicate {
				continue
			}
			seen[*rank.ID] = struct{}{}
		}
		out = append(out, rank)
	}
	return out
}

// fillRank 用目录明细补齐推荐条目里的空字段，目录自己的 published_at 非空即采用。
func fillRank(rank, detail rankcatalog.Rank) rankcatalog.Rank {
	if rank.Title == "" {
		rank.Title = detail.Title
	}
	if rank.CoverURL == "" {
		rank.CoverURL = detail.CoverURL
	}
	if rank.Description == "" {
		rank.Description = detail.Description
	}
	if rank.UpdateFrequency == "" {
		rank.UpdateFrequency = detail.UpdateFrequency
	}
	if rank.Category == nil {
		rank.Category = detail.Category
	}
	if detail.PublishedAt != nil {
		rank.PublishedAt = detail.PublishedAt
	}
	return rank
}
