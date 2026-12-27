// Package song_climax 实现歌曲高潮段时间端点（上游 module/song_climax.rs）。
//
// GET /v1/audio_climax/audio 走独立 CDN origin（expendablekmrcdn.kugou.com），
// data 参数是 [{"hash": ...}]；固定附带 kg-rc/kg-thash/kg-rec/kg-rf 头。
// 返回值以毫秒计；未知 hash 可能返回 [{}]（被过滤成空列表）。
package song_climax

import (
	"context"
	"encoding/json"
	"net/http"

	"probe/api"
	"probe/api/apivalidate"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpSongClimax,
		SnakeName:  "song_climax",
		Upstream:   "module/song_climax.rs",
		OriginHint: "climax (expendablekmrcdn.kugou.com) /v1/audio_climax/audio",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "song_climax 查询类型不匹配")
			}
			result, err := Execute(ctx, c, id, *query)
			if err != nil {
				return nil, err
			}
			return result, nil
		},
	})
}

// Query 对齐 song_climax.rs:8-11（deny_unknown_fields）：hash 必填。
type Query struct {
	Hash string
}

// Client 是 RequestEndpoint 的最小传输接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 song_climax.rs:59-88：校验 hash → 组装 data → 请求 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]ClimaxSegment, error) {
	if !apivalidate.Hash32(q.Hash) {
		return nil, apierr.New(apierr.KindInput, "歌曲hash无效")
	}
	data, err := json.Marshal([]struct {
		Hash string `json:"hash"`
	}{{Hash: q.Hash}})
	if err != nil {
		return nil, apierr.Encoding()
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginClimax,
		Path:   "/v1/audio_climax/audio",
		Method: http.MethodGet,
		Params: map[string]string{"data": string(data)},
		Headers: map[string]string{
			"kg-rc":    "1",
			"kg-thash": "5d816a0",
			"kg-rec":   "1",
			"kg-rf":    "B9EDA08A64250DEFFBCADDEE00F8F25F",
		},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
