// Package artist_detail 实现歌手详情端点（上游 module/artist_detail.rs）。
package artist_detail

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
		Op: api.OpArtistDetail, SnakeName: "artist_detail",
		Upstream: "module/artist_detail.rs", OriginHint: "openapi.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "artist_detail 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct{ ID uint64 }

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 artist_detail.rs:86-100：POST /kmr/v3/author，router=openapi，kg-tid:36。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*ArtistDetail, error) {
	if q.ID == 0 {
		return nil, apierr.New(apierr.KindInput, "歌手 ID 无效")
	}
	body, _ := json.Marshal(map[string]uint64{"author_id": q.ID})
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: "/kmr/v3/author", Router: "openapi.kugou.com",
		Method: http.MethodPost, Body: body, Headers: map[string]string{"kg-tid": "36"},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
