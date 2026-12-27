package ai_free_scene

import (
	"context"
	"net/http"
	"time"

	"probe/api"
	"probe/api/aifree"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpAIFreeScene, SnakeName: "ai_free_scene",
		Upstream: "module/ai_free_scene.rs", OriginHint: "gateway.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, _ any) (any, error) {
			ec, ok := c.(api.ExtendedClient)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "场景配置需要 discovery 传输")
			}
			return Execute(ctx, ec, id)
		},
	})
}

type Query struct{}

// DiscoveryClient 只需 RequestDiscovery（apiutil.Client / api.ExtendedClient 均满足）。
type DiscoveryClient interface {
	RequestDiscovery(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 ai_free_scene.rs:63-71：GET /concepts/v1/scene_radio/config，
// 走 request_discovery（预签名参数原样发送，不注入主站默认身份）。
func Execute(ctx context.Context, client DiscoveryClient, id apiutil.Identity) ([]Scene, error) {
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: "/concepts/v1/scene_radio/config",
		Method: http.MethodGet,
		Params: aifree.Params(id, nil, time.Now().Unix()),
		Headers: map[string]string{
			"User-Agent":   "Android16-1070-11621-130-0-GetSceneRadioConfigProtocol",
			"Content-Type": "application/json; charset=utf-8",
		},
	}
	raw, err := client.RequestDiscovery(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
