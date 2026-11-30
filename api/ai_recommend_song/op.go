// Package ai_recommend_song 实现 AI 免费听推荐端点（上游 module/ai_recommend_song.rs）。
package ai_recommend_song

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
		Op: api.OpAiRecommendSong, SnakeName: "ai_recommend_song",
		Upstream: "module/ai_recommend_song.rs", OriginHint: "gateway",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "ai_recommend_song 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 ai_recommend_song.rs:568-582（page=1、pagesize=30、source=2）。
type Query struct {
	Page     uint32
	PageSize uint32
	Source   uint32
}

const (
	defaultPage     uint32 = 1
	defaultPageSize uint32 = 30
	defaultSource   uint32 = 2
)

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// buildBody 对齐 ai_recommend_song.rs:596-608：分页值必须是数字。
func buildBody(page, pageSize, source uint32) ([]byte, error) {
	body, err := json.Marshal(map[string]any{
		"apiver":   2,
		"source":   source,
		"pagesize": pageSize,
		"page":     page,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return body, nil
}

// Execute 对齐 ai_recommend_song.rs:596-620。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*FreeListenSongs, error) {
	if q.Page == 0 {
		q.Page = defaultPage
	}
	if q.PageSize == 0 {
		q.PageSize = defaultPageSize
	}
	if q.Source == 0 {
		q.Source = defaultSource
	}
	body, err := buildBody(q.Page, q.PageSize, q.Source)
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/concepts/v1/ai/recommend_song",
		Method: http.MethodPost,
		Body:   body,
	}
	raw, reqErr := client.RequestEndpoint(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw)
}
