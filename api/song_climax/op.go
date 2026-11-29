// Package song_climax 实现歌曲高潮片段端点（上游 module/song_climax.rs）。
package song_climax

import (
	"context"
	"encoding/json"
	"net/http"

	"probe/api"
	"probe/api/apivalidate"
	"probe/apiutil"
	"probe/apierr"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpSongClimax, SnakeName: "song_climax",
		Upstream: "module/song_climax.rs", OriginHint: "climax",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "song_climax 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct{ Hash string }

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 song_climax.rs:76-101：Origin=Climax + 4 个固定头。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]ClimaxSegment, error) {
	if !apivalidate.Hash32(q.Hash) {
		return nil, apierr.New(apierr.KindInput, "歌曲hash无效")
	}
	data, _ := json.Marshal([]map[string]string{{"hash": q.Hash}})
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginClimax,
		Path:   "/v1/audio_climax/audio",
		Method: http.MethodGet,
		Params: map[string]string{"data": string(data)},
		Headers: map[string]string{
			"kg-rc": "1", "kg-thash": "5d816a0", "kg-rec": "1",
			"kg-rf": "B9EDA08A64250DEFFBCADDEE00F8F25F",
		},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
