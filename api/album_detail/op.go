// Package album_detail 实现专辑详情端点（上游 module/album_detail.rs）。
package album_detail

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpAlbumDetail, SnakeName: "album_detail",
		Upstream: "module/album_detail.rs", OriginHint: "openapi.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "album_detail 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct{ ID uint64 }

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 album_detail.rs:120-140：POST /kmr/v2/albums，router=openapi，kg-tid:255。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*AlbumDetail, error) {
	if q.ID == 0 {
		return nil, apierr.New(apierr.KindInput, "专辑 ID 无效")
	}
	body, _ := json.Marshal(map[string]any{
		"data": []map[string]string{{"album_id": strconvU(q.ID)}}, "is_buy": 0,
		"fields": "album_id,album_name,publish_date,sizable_cover,intro,language,is_publish,heat,type,quality,authors,exclusive,author_name,trans_param,publish_company",
	})
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: "/kmr/v2/albums", Router: "openapi.kugou.com",
		Method: http.MethodPost, Body: body,
		Headers: map[string]string{"kg-tid": "255"},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}

func strconvU(v uint64) string { return strconv.FormatUint(v, 10) }
