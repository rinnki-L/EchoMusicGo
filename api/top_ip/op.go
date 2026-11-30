// Package top_ip 实现每日推荐 IP 歌单端点（上游 module/top_ip.rs）。
package top_ip

import (
	"context"
	"net/http"

	"probe/api"
	"probe/api/playlistcard"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpTopIp, SnakeName: "top_ip",
		Upstream: "module/top_ip.rs", OriginHint: "musicadservice.kugou.com",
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

// Execute 对齐 top_ip.rs:66-80：POST /v1/daily_recommend，router=musicadservice，body {"tags":{}}。
func Execute(ctx context.Context, client Client, id apiutil.Identity) ([]playlistcard.PlaylistCard, error) {
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: "/v1/daily_recommend",
		Router: "musicadservice.kugou.com", Method: http.MethodPost,
		Params: map[string]string{"clientver": "12349", "area_code": "1"},
		Body:   []byte(`{"tags":{}}`),
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
