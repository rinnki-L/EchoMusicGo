// Package everyday_recommend 实现每日推荐端点（上游 module/everyday_recommend.rs）。
package everyday_recommend

import (
	"context"
	"net/http"

	"probe/api"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpEverydayRecommend, SnakeName: "everyday_recommend",
		Upstream: "module/everyday_recommend.rs", OriginHint: "everydayrec.service.kugou.com",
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

// Execute 对齐 everyday_recommend.rs:39-49：POST /everyday_song_recommend，platform=ios。
func Execute(ctx context.Context, client Client, id apiutil.Identity) (*DailyRecommendations, error) {
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: "/everyday_song_recommend",
		Router: "everydayrec.service.kugou.com", Method: http.MethodPost,
		Params: map[string]string{"platform": "ios"},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
