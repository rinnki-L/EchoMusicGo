// Package rank_audio 实现排行榜歌曲端点（上游 module/rank_audio.rs）。
package rank_audio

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
		Op: api.OpRankAudio, SnakeName: "rank_audio",
		Upstream: "module/rank_audio.rs", OriginHint: "openapi.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "rank_audio 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 rank_audio.rs:14-18。
type Query struct {
	RankID uint64
}

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// buildBody 是纯函数，保持上游 json! 宏的键序（serde_json 默认 BTreeMap）。
func buildBody(rankID uint64) ([]byte, error) {
	body, err := json.Marshal(map[string]any{
		"show_portrait_mv":        1,
		"show_type_total":         1,
		"filter_original_remarks": 1,
		"area_code":               1,
		"pagesize":                100,
		"rank_cid":                0,
		"type":                    1,
		"page":                    1,
		"rank_id":                 rankID,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return body, nil
}

// Execute 对齐 rank_audio.rs:407-427。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*RankSongs, error) {
	if q.RankID == 0 {
		return nil, apierr.New(apierr.KindInput, "排行榜无效")
	}
	body, err := buildBody(q.RankID)
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin:  apiutil.OriginGateway,
		Path:    "/openapi/kmr/v2/rank/audio",
		Method:  http.MethodPost,
		Body:    body,
		Headers: map[string]string{"kg-tid": "369"},
	}
	raw, reqErr := client.RequestEndpoint(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw)
}
