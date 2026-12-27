// Package song_ranking_filter 实现歌曲上榜详情端点（上游 module/song_ranking_filter.rs）。
//
// 它是 song_ranking（module/song_ranking.rs）的 details 分支数据：song_ranking 给
// 汇总上榜记录，本端点给某首歌在「平台 / 地区」维度的 count 与 top_ranking 分页明细。
//
// GET /grow/v1/song_ranking/unlock/v2/ranking_filter 走普通网关，匿名可用。
package song_ranking_filter

import (
	"context"
	"net/http"
	"strconv"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpSongRankingFilter,
		SnakeName:  "song_ranking_filter",
		Upstream:   "module/song_ranking_filter.rs",
		OriginHint: "gateway.kugou.com /grow/v1/song_ranking/unlock/v2/ranking_filter",
		NewQuery:   func() any { return &Query{Page: 1, PageSize: 30} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "song_ranking_filter 查询类型不匹配")
			}
			result, err := Execute(ctx, c, id, *query)
			if err != nil {
				return nil, err
			}
			return result, nil
		},
	})
}

// Query 对齐 song_ranking_filter.rs:9-16：album_audio_id + page(默认1)/page_size(默认30)。
type Query struct {
	AlbumAudioID uint64
	Page         uint32
	PageSize     uint32
}

// Client 是 RequestEndpoint 的最小传输接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 song_ranking_filter.rs:59-78：组装参数 → 请求 → Convert。
// 注意：上游不做入参校验，page/page_size 缺省按 default 归一。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Ranking, error) {
	page := q.Page
	if page == 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize == 0 {
		pageSize = 30
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/grow/v1/song_ranking/unlock/v2/ranking_filter",
		Method: http.MethodGet,
		Params: map[string]string{
			"album_audio_id": strconv.FormatUint(q.AlbumAudioID, 10),
			"page":           strconv.FormatUint(uint64(page), 10),
			"pagesize":       strconv.FormatUint(uint64(pageSize), 10),
		},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
