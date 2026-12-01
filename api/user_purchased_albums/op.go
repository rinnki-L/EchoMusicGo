// Package user_purchased_albums 对齐上游 module/user_purchased_albums.rs：
// 当前账号已购专辑（按页）。
package user_purchased_albums

import (
	"context"
	"encoding/json"
	"net/http"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserPurchasedAlbums,
		SnakeName:  "user_purchased_albums",
		Upstream:   "module/user_purchased_albums.rs",
		OriginHint: "gateway.kugou.com /openapi/v1/copyright/get_album_goods",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_purchased_albums 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐上游 Query：page（>=1）、page_size（1..=100）。
type Query struct {
	Page     uint32
	PageSize uint32
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 user_purchased_albums.rs:84-115。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.Page[PurchasedAlbum], error) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	if q.Page == 0 || q.PageSize < 1 || q.PageSize > 100 {
		return nil, apierr.New(apierr.KindInput, "已购专辑分页参数无效")
	}
	body, err := json.Marshal(map[string]any{
		"appid":     3116,
		"userid":    id.UserID,
		"token":     id.Token,
		"page":      q.Page,
		"pagesize":  q.PageSize,
		"clientver": "11440",
		"deleted":   0,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/openapi/v1/copyright/get_album_goods",
		Method: http.MethodPost,
		Body:   body,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw, q.Page, q.PageSize)
}
