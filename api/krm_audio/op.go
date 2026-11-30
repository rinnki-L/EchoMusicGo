// Package krm_audio 实现歌曲资料展示端点（上游 module/krm_audio.rs）。
package krm_audio

import (
	"context"
	"encoding/json"
	"net/http"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpKrmAudio, SnakeName: "krm_audio",
		Upstream: "module/krm_audio.rs", OriginHint: "openapi.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "krm_audio 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 krm_audio.rs:100-104。
type Query struct {
	AlbumAudioIDs []uint64
}

const maxIDs = 100
const chunkSize = 50

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// buildBody 是纯函数，保持上游 json! 宏的键序（serde_json 默认 BTreeMap）。
func buildBody(ids []uint64) ([]byte, error) {
	resources := make([]map[string]uint64, 0, len(ids))
	for _, id := range ids {
		resources = append(resources, map[string]uint64{"entity_id": id})
	}
	body, err := json.Marshal(map[string]any{
		"data":   resources,
		"fields": "album_info,base,authors.base,extra",
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return body, nil
}

// Execute 对齐 krm_audio.rs:214-254：按 50 个分块，顺序请求并拼接结果。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]SongPresentation, error) {
	if len(q.AlbumAudioIDs) == 0 || len(q.AlbumAudioIDs) > maxIDs {
		return nil, apierr.New(apierr.KindInput, "歌曲资料批量ID无效")
	}
	seen := make(map[uint64]struct{}, len(q.AlbumAudioIDs))
	for _, v := range q.AlbumAudioIDs {
		if v == 0 {
			return nil, apierr.New(apierr.KindInput, "歌曲资料批量ID无效")
		}
		if _, ok := seen[v]; ok {
			return nil, apierr.New(apierr.KindInput, "歌曲资料批量ID无效")
		}
		seen[v] = struct{}{}
	}

	presentations := make([]SongPresentation, 0)
	for start := 0; start < len(q.AlbumAudioIDs); start += chunkSize {
		end := start + chunkSize
		if end > len(q.AlbumAudioIDs) {
			end = len(q.AlbumAudioIDs)
		}
		body, err := buildBody(q.AlbumAudioIDs[start:end])
		if err != nil {
			return nil, err
		}
		ep := apiutil.Endpoint{
			Origin:  apiutil.OriginGateway,
			Path:    "/kmr/v2/audio",
			Router:  "openapi.kugou.com",
			Method:  http.MethodPost,
			Body:    body,
			Headers: map[string]string{"kg-tid": "238"},
		}
		raw, reqErr := client.RequestEndpoint(ctx, id, ep)
		if reqErr != nil {
			return nil, reqErr
		}
		items, convErr := Convert(raw)
		if convErr != nil {
			return nil, convErr
		}
		presentations = append(presentations, items...)
	}
	return presentations, nil
}
