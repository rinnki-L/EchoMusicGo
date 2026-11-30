// Package rank_top 实现排行榜端点（上游 module/rank_top.rs）。
package rank_top

import (
	"context"
	"net/http"

	"probe/api"
	"probe/api/rankcatalog"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpRankTop, SnakeName: "rank_top",
		Upstream: "module/rank_top.rs", OriginHint: "gateway",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, _ any) (any, error) {
			return Execute(ctx, c, id)
		},
	})
}

type Query struct{}

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 rank_top.rs:23-31：GET /mobileservice/api/v5/rank/rec_rank_list。
func Execute(ctx context.Context, client Client, id apiutil.Identity) ([]rankcatalog.Rank, error) {
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: "/mobileservice/api/v5/rank/rec_rank_list", Method: http.MethodGet,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
