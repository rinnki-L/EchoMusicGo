// Package effects_brand 实现「耳机品牌」目录端点（上游 module/effects_brand.rs）。
//
// 公共 CDN 目录（Origin::EffectsCatalog）走 clear_defaults 传输。
package effects_brand

import (
	"context"
	"net/http"
	"strconv"

	"probe/api"
	"probe/api/audioeffect"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpEffectsBrand,
		SnakeName:  "effects_brand",
		Upstream:   "module/effects_brand.rs",
		OriginHint: "effects_catalog (mobilecdngz.kugou.com) /api/v5/earphone/get_brand",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "effects_brand 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "effects_brand 缺少清空默认值传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 effects_brand.rs:9-13（deny_unknown_fields）：page / page_size。
type Query struct {
	Page     uint32
	PageSize uint32
}

// Client 需要 request_effect_catalog 的清空默认值传输（apiutil.Client 天然满足）。
type Client interface {
	RequestClearDefaults(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 effects_brand.rs:15-40：分页校验 → 参数 → 请求 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (domain.Page[Brand], error) {
	if err := audioeffect.Paging(q.Page, q.PageSize); err != nil {
		return domain.Page[Brand]{}, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginEffectsCatalog,
		Path:   "/api/v5/earphone/get_brand",
		Method: http.MethodGet,
		Params: map[string]string{
			"sort":     "1",
			"page":     strconv.FormatUint(uint64(q.Page), 10),
			"pagesize": strconv.FormatUint(uint64(q.PageSize), 10),
		},
	}
	raw, err := client.RequestClearDefaults(ctx, id, ep)
	if err != nil {
		return domain.Page[Brand]{}, apierr.Coerce(err)
	}
	return Convert(raw, q.Page, q.PageSize)
}
