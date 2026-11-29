// Package search_hot 实现热搜 Tab 端点（上游 module/search_hot.rs）。
package search_hot

import (
	"context"
	"net/http"

	"probe/api"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpSearchHot,
		SnakeName:  "search_hot",
		Upstream:   "module/search_hot.rs",
		OriginHint: "msearch.kugou.com",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, _ any) (any, error) {
			return Execute(ctx, c, id)
		},
	})
}

// Query 无字段（热搜 Tab 无入参）。
type Query struct{}

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 search_hot.rs:62-74：GET /api/v3/search/hot_tab，router=msearch.kugou.com。
func Execute(ctx context.Context, client Client, id apiutil.Identity) ([]domain.HotSearchGroup, error) {
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/api/v3/search/hot_tab",
		Router: "msearch.kugou.com",
		Method: http.MethodGet,
		Params: map[string]string{"navid": "1", "plat": "2"},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
