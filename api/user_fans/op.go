package user_fans

import (
	"context"
	"net/http"
	"time"

	"probe/api"
	"probe/api/socialkit"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserFans,
		SnakeName:  "user_fans",
		Upstream:   "module/user_fans.rs",
		OriginHint: "gateway.kugou.com /v2/fans_list (x-router relationuser.kugou.com, request_grade)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			if _, ok := q.(*Query); !ok {
				return nil, apierr.New(apierr.KindInput, "user_fans 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_fans 缺少模式化传输能力")
			}
			return Execute(ctx, client, id, Query{})
		},
	})
}

// Query 无字段：粉丝列表固定取当前账号。
type Query struct{}

// Client 需要模式化传输实现 request_grade（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// Execute 对齐 user_fans.rs:105-121：账号校验 → user_protocol body → request_grade。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query, now ...uint64) (*domain.SocialPage, error) {
	if apiErr := socialkit.RequireAccount(id); apiErr != nil {
		return nil, apiErr
	}
	var timestamp uint64
	if len(now) > 0 {
		timestamp = now[0]
	} else {
		timestamp = uint64(time.Now().Unix())
	}
	body, err := socialkit.Body(id, timestamp)
	if err != nil {
		return nil, err
	}
	raw, err := client.RequestEndpointMode(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v2/fans_list",
		Router: "relationuser.kugou.com",
		Method: http.MethodPost,
		Params: map[string]string{"dfid": id.DFID},
		Body:   body,
	}, apiutil.ModeComment)
	if err != nil {
		return nil, err
	}
	page, apiErr := Convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return page, nil
}
