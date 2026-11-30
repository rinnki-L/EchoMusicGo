// Package top_album 实现新专辑推荐端点（上游 module/top_album.rs）。
package top_album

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
		Op: api.OpTopAlbum, SnakeName: "top_album",
		Upstream: "module/top_album.rs", OriginHint: "musicadservice.kugou.com",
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

// buildBody 是纯函数，保持上游 json! 宏的键序（serde_json 默认 BTreeMap）。
func buildBody(id apiutil.Identity) ([]byte, error) {
	body, err := json.Marshal(map[string]any{
		"apiver":   20,
		"token":    id.Token,
		"page":     1,
		"pagesize": 30,
		"withpriv": 1,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return body, nil
}

// Execute 对齐 top_album.rs:123-139。
func Execute(ctx context.Context, client Client, id apiutil.Identity) (*Albums, error) {
	body, err := buildBody(id)
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/musicadservice/v1/mobile_newalbum_sp",
		Method: http.MethodPost,
		Body:   body,
	}
	raw, reqErr := client.RequestEndpoint(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw)
}
