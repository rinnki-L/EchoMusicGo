// Package effects_brand_detail 实现「耳机型号」目录端点（上游 module/
// effects_brand_detail.rs）。注意上游路径是 /api/v5/earphone/get_model，与
// operation 名 get_model（音效市场）不是同一端点。
package effects_brand_detail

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
		Op:         api.OpEffectsBrandDetail,
		SnakeName:  "effects_brand_detail",
		Upstream:   "module/effects_brand_detail.rs",
		OriginHint: "effects_catalog (mobilecdngz.kugou.com) /api/v5/earphone/get_model",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "effects_brand_detail 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "effects_brand_detail 缺少清空默认值传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 effects_brand_detail.rs:11-16（deny_unknown_fields）。
type Query struct {
	Page     uint32
	PageSize uint32
	BrandID  uint64
}

// Client 需要 request_effect_catalog 的清空默认值传输（apiutil.Client 天然满足）。
type Client interface {
	RequestClearDefaults(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 effects_brand_detail.rs:18-49：分页校验 + brand_id≠0 → 请求 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (domain.Page[audioeffect.Effect], error) {
	if err := audioeffect.Paging(q.Page, q.PageSize); err != nil {
		return domain.Page[audioeffect.Effect]{}, err
	}
	if q.BrandID == 0 {
		return domain.Page[audioeffect.Effect]{}, apierr.New(apierr.KindInput, "耳机品牌无效")
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginEffectsCatalog,
		Path:   "/api/v5/earphone/get_model",
		Method: http.MethodGet,
		Params: map[string]string{
			"brand_id": strconv.FormatUint(q.BrandID, 10),
			"page":     strconv.FormatUint(uint64(q.Page), 10),
			"pagesize": strconv.FormatUint(uint64(q.PageSize), 10),
		},
	}
	raw, err := client.RequestClearDefaults(ctx, id, ep)
	if err != nil {
		return domain.Page[audioeffect.Effect]{}, apierr.Coerce(err)
	}
	return Convert(raw, q.Page, q.PageSize)
}
