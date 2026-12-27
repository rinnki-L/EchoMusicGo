// Package kmr_audio_mv 实现「歌曲对应 MV」端点（上游 module/kmr_audio_mv.rs）。
package kmr_audio_mv

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"probe/api"
	"probe/api/videokit"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpKmrAudioMv,
		SnakeName:  "kmr_audio_mv",
		Upstream:   "module/kmr_audio_mv.rs",
		OriginHint: "gateway.kugou.com /kmr/v1/audio/mv (x-router openapi.kugou.com)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "kmr_audio_mv 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 kmr_audio_mv.rs:8-11。
type Query struct {
	AlbumAudioID uint64
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// buildBody 对齐 kmr_audio_mv.rs:170-186。
func buildBody(q Query) ([]byte, error) {
	body, err := json.Marshal(map[string]any{
		"data":   []map[string]any{{"album_audio_id": strconv.FormatUint(q.AlbumAudioID, 10)}},
		"fields": "mkv,tags,h264,h265,authors",
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return body, nil
}

// Execute 对齐 kmr_audio_mv.rs:169-190：POST 明文 body（kg-tid=38）→ Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]videokit.Video, error) {
	body, err := buildBody(q)
	if err != nil {
		return nil, err
	}
	raw, rerr := client.RequestEndpoint(ctx, id, apiutil.Endpoint{
		Origin:  apiutil.OriginGateway,
		Path:    "/kmr/v1/audio/mv",
		Router:  "openapi.kugou.com",
		Method:  http.MethodPost,
		Body:    body,
		Headers: map[string]string{"kg-tid": "38"},
	})
	if rerr != nil {
		return nil, apierr.Coerce(rerr)
	}
	return Convert(raw)
}
