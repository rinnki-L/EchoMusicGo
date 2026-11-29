package user_vip_detail

import (
	"context"
	"net/http"

	"probe/api"
	"probe/apiutil"
	"probe/apierr"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserVipDetail,
		SnakeName:  "user_vip_detail",
		Upstream:   "module/user_vip_detail.rs",
		OriginHint: "vip",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_vip_detail 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 无字段：身份来自 apiutil.Identity。
type Query struct{}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足，测试注入假实现）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 user_vip_detail.rs:150-169：登录校验 → 固定 Endpoint → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Memberships, error) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginVip,
		Path:   "/v1/get_union_vip",
		Method: http.MethodGet,
		Params: map[string]string{"busi_type": "concept"},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
