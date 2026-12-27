// Package get_model 实现「音效市场」目录端点（上游 module/get_model.rs）。
//
// 注意：上游 operation 名 get_model 与文件 module/get_model.rs 指的是「音效市场」
// （/ocean/v6/sound/list），与耳机型号的 /api/v5/earphone/get_model
// （effects_brand_detail）不是同一端点。本端点走普通网关请求（Origin::Gateway，
// 带账号/设备默认参数与 Android 签名），不是公共 CDN 的 clear_defaults 传输。
package get_model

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
		Op:         api.OpGetModel,
		SnakeName:  "get_model",
		Upstream:   "module/get_model.rs",
		OriginHint: "gateway (kugou.com) /ocean/v6/sound/list",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "get_model 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 get_model.rs:12-17（deny_unknown_fields）：page / page_size / sort。
type Query struct {
	Page     uint32
	PageSize uint32
	Sort     uint32
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 get_model.rs:19-50：分页校验 + sort∈{2,3,4} → 固定参数 → 网关请求。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (domain.Page[audioeffect.Effect], error) {
	if err := audioeffect.Paging(q.Page, q.PageSize); err != nil {
		return domain.Page[audioeffect.Effect]{}, err
	}
	if q.Sort != 2 && q.Sort != 3 && q.Sort != 4 {
		return domain.Page[audioeffect.Effect]{}, apierr.New(apierr.KindInput, "音效排序无效")
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/ocean/v6/sound/list",
		Method: http.MethodGet,
		Params: map[string]string{
			"super_vip": "1",
			"sound_ver": "2",
			"apiver":    "3",
			"classify":  "2,3",
			"plat":      "2",
			"privilege": "1",
			"page":      strconv.FormatUint(uint64(q.Page), 10),
			"pagesize":  strconv.FormatUint(uint64(q.PageSize), 10),
			"sort":      strconv.FormatUint(uint64(q.Sort), 10),
		},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return domain.Page[audioeffect.Effect]{}, apierr.Coerce(err)
	}
	return Convert(raw, q.Page, q.PageSize)
}

// Convert 对齐 get_model.rs:51-53：复用 audio_effect::catalog_page(...,"market")。
func Convert(raw []byte, page, size uint32) (domain.Page[audioeffect.Effect], error) {
	return audioeffect.CatalogPage(raw, page, size, "market")
}
