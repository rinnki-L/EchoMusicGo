package user_verify

import (
	"context"
	"net/http"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserVerify,
		SnakeName:  "user_verify",
		Upstream:   "module/user_verify.rs",
		OriginHint: "gateway+tracker",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				// 兼容 nil query（无入参端点）。
				if q == nil {
					dto, apiErr := Execute(ctx, c, id)
					if apiErr != nil {
						return nil, apiErr
					}
					return dto, nil
				}
				return nil, apierr.New(apierr.KindInput, "user_verify 查询类型不匹配")
			}
			_ = query
			dto, apiErr := Execute(ctx, c, id)
			if apiErr != nil {
				return nil, apiErr
			}
			return dto, nil
		},
	})
}

// Query 对齐 user_verify.rs：无入参。
type Query struct{}

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// trackerRouter 对齐 user_verify.rs:65 的 router="trackercdngz.kugou.com"。
// 上游通过 x-router 头指向 tracker（网关转发），不是改目标 host。
const trackerRouter = "trackercdngz.kugou.com"

// Execute 对齐 user_verify.rs:55-74：无入参校验，装配 GET 请求后 Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity) (*UserAuthorization, *apierr.ApiError) {
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v1/user_verify",
		Router: trackerRouter,
		Method: http.MethodGet,
		Params: map[string]string{"module_id": "51"},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, asApiError(err)
	}
	return Convert(raw)
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
