package user_follow_add

import (
	"context"
	"net/http"
	"time"

	"probe/api"
	"probe/api/socialkit"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserFollowAdd,
		SnakeName:  "user_follow_add",
		Upstream:   "module/user_follow_add.rs",
		OriginHint: "gateway.kugou.com /v2/follow (request_relation)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_follow_add 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_follow_add 缺少模式化传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 user_follow_add.rs:53（target 为被关注用户）。
type Query struct {
	Target uint64
}

// Client 需要模式化传输实现 request_relation（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// Execute 对齐 user_follow_add.rs:54-77：relation body + headers → POST /v2/follow。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query, now ...uint64) (*FollowChange, error) {
	if apiErr := socialkit.RequireAccount(id); apiErr != nil {
		return nil, apiErr
	}
	var timestamp uint64
	if len(now) > 0 {
		timestamp = now[0]
	} else {
		timestamp = uint64(time.Now().Unix())
	}
	body, err := socialkit.RelationBody(id, q.Target, timestamp)
	if err != nil {
		return nil, err
	}
	raw, err := client.RequestEndpointMode(ctx, id, apiutil.Endpoint{
		Origin:  apiutil.OriginGateway,
		Path:    "/v2/follow",
		Method:  http.MethodPost,
		Params:  map[string]string{"dfid": id.DFID},
		Body:    body,
		Headers: socialkit.RelationHeaders(id, "relation.user.kugou.com"),
	}, apiutil.ModeComment)
	if err != nil {
		return nil, err
	}
	change, apiErr := Convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return change, nil
}
