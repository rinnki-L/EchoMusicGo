// Package song_ranking 实现歌曲排行榜信息端点（上游 module/song_ranking.rs）。
package song_ranking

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
		Op: api.OpSongRanking, SnakeName: "song_ranking",
		Upstream: "module/song_ranking.rs", OriginHint: "gateway",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "song_ranking 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 song_ranking.rs:8-15。
type Query struct {
	AlbumAudioID uint64
	Page         uint32
	PageSize     uint32
}

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 song_ranking.rs:70-83：page/size 不进 params（仅 album_audio_id）。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Ranking, error) {
	if q.AlbumAudioID == 0 {
		return nil, apierr.New(apierr.KindInput, "歌曲标识无效")
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/grow/v1/song_ranking/play_page/ranking_info",
		Method: http.MethodGet,
		Params: map[string]string{"album_audio_id": strconv.FormatUint(q.AlbumAudioID, 10)},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
