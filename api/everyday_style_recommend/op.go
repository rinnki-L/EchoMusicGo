// Package everyday_style_recommend 实现风格推荐端点。
package everyday_style_recommend

import (
	"context"
	"net/http"
	"strings"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpEverydayStyleRecommend, SnakeName: "everyday_style_recommend",
		Upstream: "module/everyday_style_recommend.rs", OriginHint: "gateway",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "everyday_style_recommend 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct{ TagIDs []string }

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 everyday_style_recommend.rs:62-79：校验 tag_ids，POST，params tagids=join(",")。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*StyleRecommendations, error) {
	if len(q.TagIDs) > 128 {
		return nil, apierr.New(apierr.KindInput, "风格标签无效")
	}
	for _, s := range q.TagIDs {
		if s == "" || len(s) > 32 || !isAlnum(s) {
			return nil, apierr.New(apierr.KindInput, "风格标签无效")
		}
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: "/everydayrec.service/everyday_style_recommend",
		Method: http.MethodPost, Body: []byte(`{}`),
		Params: map[string]string{"tagids": strings.Join(q.TagIDs, ",")},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}

func isAlnum(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return false
		}
	}
	return true
}
