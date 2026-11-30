// Package favorite_count 实现收藏数端点（上游 module/favorite_count.rs）。
package favorite_count

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpFavoriteCount, SnakeName: "favorite_count",
		Upstream: "module/favorite_count.rs", OriginHint: "gateway",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "favorite_count 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct{ IDs []uint64 }

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 favorite_count.rs:42-51：GET /count/v1/audio/mget_collect。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]Count, error) {
	if len(q.IDs) == 0 {
		return nil, apierr.New(apierr.KindInput, "歌曲 ID 列表为空")
	}
	parts := make([]string, 0, len(q.IDs))
	for _, id := range q.IDs {
		parts = append(parts, strconv.FormatUint(id, 10))
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/count/v1/audio/mget_collect",
		Method: http.MethodGet,
		Params: map[string]string{"mixsongids": strings.Join(parts, ",")},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
