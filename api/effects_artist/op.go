// Package effects_artist 实现「音效师」目录端点（上游 module/effects_artist.rs）。
//
// 公共 CDN 目录（Origin::EffectsCatalog）走 clear_defaults：URL 不注入账号/设备
// 默认参数，但仍用 Android 参数签名（request.rs:400-410 request_effect_catalog）。
package effects_artist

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
		Op:         api.OpEffectsArtist,
		SnakeName:  "effects_artist",
		Upstream:   "module/effects_artist.rs",
		OriginHint: "effects_catalog (mobilecdngz.kugou.com) /api/v3/sound/list",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "effects_artist 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "effects_artist 缺少清空默认值传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 effects_artist.rs:12-17（deny_unknown_fields）：page / page_size。
type Query struct {
	Page     uint32
	PageSize uint32
}

// Client 需要 request_effect_catalog 的清空默认值传输（apiutil.Client 天然满足）。
type Client interface {
	RequestClearDefaults(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 effects_artist.rs:19-49：分页校验 → 固定参数 → 请求 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (domain.Page[audioeffect.Effect], error) {
	if err := audioeffect.Paging(q.Page, q.PageSize); err != nil {
		return domain.Page[audioeffect.Effect]{}, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginEffectsCatalog,
		Path:   "/api/v3/sound/list",
		Method: http.MethodGet,
		Params: map[string]string{
			"plat":     "2",
			"version":  "12460",
			"apiver":   "2",
			"sort":     "1",
			"classify": "1",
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

// Convert 对齐 effects_artist.rs:50-52：复用 audio_effect::catalog_page(...,"artist")。
func Convert(raw []byte, page, size uint32) (domain.Page[audioeffect.Effect], error) {
	return audioeffect.CatalogPage(raw, page, size, "artist")
}
