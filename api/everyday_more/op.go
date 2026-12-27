// Package everyday_more 实现每日推荐「追加一批」端点（上游 module/everyday_more.rs）。
package everyday_more

import (
	"context"
	"net/http"

	"probe/api"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpEverydayMore, SnakeName: "everyday_more",
		Upstream: "module/everyday_more.rs", OriginHint: "everydayrec.service.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, _ any) (any, error) {
			return Execute(ctx, c, id)
		},
	})
}

// Query 无入参（上游有 identity 与固定 body）。
type Query struct{}

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 everyday_more.rs:38-52：POST /everyday/api/v1/more，平台放在 JSON
// body（不同于普通日推把 platform 放进 query），router=everydayrec.service.kugou.com。
func Execute(ctx context.Context, client Client, id apiutil.Identity) (*More, error) {
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: "/everyday/api/v1/more",
		Router: "everydayrec.service.kugou.com", Method: http.MethodPost,
		Body: []byte(`{"platform":"ios"}`),
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
