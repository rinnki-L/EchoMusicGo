// Package song_ranking_filter 实现排行榜筛选端点（上游 module/song_ranking_filter.rs）。
package song_ranking_filter

import (
	"context"
	"net/http"
	"strconv"

	"probe/api"
	"probe/apiutil"
	"probe/apierr"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpSongRankingFilter, SnakeName: "song_ranking_filter",
		Upstream: "module/song_ranking_filter.rs", OriginHint: "gateway",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "song_ranking_filter 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 song_ranking_filter.rs:8-15。
type Query struct {
	AlbumAudioID uint64
	Page         uint32
	PageSize     uint32
}

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 song_ranking_filter.rs:64-72：album_audio_id/page/pagesize 都进 params。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Ranking, error) {
	if q.AlbumAudioID == 0 {
		return nil, apierr.New(apierr.KindInput, "歌曲标识无效")
	}
	if q.Page == 0 {
		q.Page = 1
	}
	if q.PageSize == 0 {
		q.PageSize = 30
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/grow/v1/song_ranking/unlock/v2/ranking_filter",
		Method: http.MethodGet,
		Params: map[string]string{
			"album_audio_id": strconv.FormatUint(q.AlbumAudioID, 10),
			"page":           strconv.FormatUint(uint64(q.Page), 10),
			"pagesize":       strconv.FormatUint(uint64(q.PageSize), 10),
		},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
