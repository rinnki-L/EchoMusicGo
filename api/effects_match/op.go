// Package effects_match 实现「耳机匹配」端点（上游 module/effects_match.rs）。
//
// 按当前设备/账号返回推荐的耳机型号音效（common）；无推荐时返回 nil，不伪造对象。
package effects_match

import (
	"context"
	"net/http"

	"probe/api"
	"probe/api/audioeffect"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpEffectsMatch,
		SnakeName:  "effects_match",
		Upstream:   "module/effects_match.rs",
		OriginHint: "effects_catalog (mobilecdngz.kugou.com) /api/v5/earphone/match",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			if _, ok := q.(*Query); !ok {
				return nil, apierr.New(apierr.KindInput, "effects_match 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "effects_match 缺少清空默认值传输能力")
			}
			return Execute(ctx, client, id)
		},
	})
}

// Query 对齐 effects_match.rs：无入参（保留空结构供注册表契约使用）。
type Query struct{}

// Client 需要 request_effect_catalog 的清空默认值传输（apiutil.Client 天然满足）。
type Client interface {
	RequestClearDefaults(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 effects_match.rs:38-57：固定参数 → 请求 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity) (*audioeffect.Effect, error) {
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginEffectsCatalog,
		Path:   "/api/v5/earphone/match",
		Method: http.MethodGet,
		Params: map[string]string{
			"plat":    "2",
			"version": "12460",
		},
	}
	raw, err := client.RequestClearDefaults(ctx, id, ep)
	if err != nil {
		return nil, apierr.Coerce(err)
	}
	return Convert(raw)
}
