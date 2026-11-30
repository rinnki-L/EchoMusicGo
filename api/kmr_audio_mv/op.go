// Package kmr_audio_mv 实现歌曲关联 MV 端点（上游 module/kmr_audio_mv.rs）。
package kmr_audio_mv

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpKmrAudioMv, SnakeName: "kmr_audio_mv",
		Upstream: "module/kmr_audio_mv.rs", OriginHint: "openapi.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "kmr_audio_mv 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 kmr_audio_mv.rs:8-12。
type Query struct {
	AlbumAudioID uint64
}

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// buildBody 是纯函数，保持上游 json! 宏的键序（serde_json 默认 BTreeMap）。
func buildBody(albumAudioID uint64) ([]byte, error) {
	body, err := json.Marshal(map[string]any{
		"data": []map[string]string{
			{"album_audio_id": strconv.FormatUint(albumAudioID, 10)},
		},
		"fields": "mkv,tags,h264,h265,authors",
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return body, nil
}

// Execute 对齐 kmr_audio_mv.rs:153-156。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]Video, error) {
	if q.AlbumAudioID == 0 {
		return nil, apierr.New(apierr.KindInput, "歌曲标识无效")
	}
	body, err := buildBody(q.AlbumAudioID)
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin:  apiutil.OriginGateway,
		Path:    "/kmr/v1/audio/mv",
		Router:  "openapi.kugou.com",
		Method:  http.MethodPost,
		Body:    body,
		Headers: map[string]string{"kg-tid": "38"},
	}
	raw, reqErr := client.RequestEndpoint(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw)
}
