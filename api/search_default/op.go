// Package search_default 实现默认搜索词端点（上游 module/search_default.rs）。
package search_default

import (
	"context"
	"fmt"
	"net/http"

	"probe/api"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpSearchDefault, SnakeName: "search_default",
		Upstream: "module/search_default.rs", OriginHint: "gateway",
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

// Execute 对齐 search_default.rs:71-85：POST，body 精确字节串需原样（签名基于该串）。
func Execute(ctx context.Context, client Client, id apiutil.Identity) (*DefaultSearch, error) {
	body := []byte(fmt.Sprintf(`{"plat":0,"userid":%d,"tags":"{}","vip_type":65530,"m_type":0,"own_ads":{},"ability":"3","sources":[],"bitmap":2,"mode":"normal"}`, id.UserID))
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/searchnofocus/v1/search_no_focus_word",
		Method: http.MethodPost,
		Params: map[string]string{"clientver": "12329"},
		Body:   body,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
