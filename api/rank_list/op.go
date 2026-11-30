// Package rank_list 实现排行榜端点（上游 module/rank_list.rs）。
package rank_list

import (
	"context"
	"net/http"

	"probe/api"
	"probe/api/rankcatalog"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpRankList, SnakeName: "rank_list",
		Upstream: "module/rank_list.rs", OriginHint: "gateway",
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

// Execute 对齐 rank_list.rs:23-31：GET /ocean/v6/rank/list。
func Execute(ctx context.Context, client Client, id apiutil.Identity) ([]rankcatalog.Rank, error) {
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: "/ocean/v6/rank/list", Method: http.MethodGet,
	}
	ep.Params = map[string]string{"plat": "2", "withsong": "1", "parentid": "0"}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
