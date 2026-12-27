package user_friends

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
		Op:         api.OpUserFriends,
		SnakeName:  "user_friends",
		Upstream:   "module/user_friends.rs",
		OriginHint: "gateway.kugou.com /v1/friends_list (x-router relationuser.kugou.com, request_grade)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			if _, ok := q.(*Query); !ok {
				return nil, apierr.New(apierr.KindInput, "user_friends 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_friends 缺少模式化传输能力")
			}
			return Execute(ctx, client, id, Query{})
		},
	})
}

// Query 无字段：好友列表固定取当前账号。
type Query struct{}

// Client 需要模式化传输实现 request_grade（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// Execute 对齐 user_friends.rs:139-155：user_protocol body → POST /v1/friends_list。
// 上游未单独 require_account，body() 内部完成账号校验。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query, now ...uint64) (*domain.SocialPage, error) {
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
		Path:   "/v1/friends_list",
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
