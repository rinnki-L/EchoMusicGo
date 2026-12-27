package user_follow_del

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
		Op:         api.OpUserFollowDel,
		SnakeName:  "user_follow_del",
		Upstream:   "module/user_follow_del.rs",
		OriginHint: "gateway.kugou.com /v1/unfollow (request_relation)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_follow_del 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_follow_del 缺少模式化传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 user_follow_del.rs:45。
type Query struct {
	Target uint64
}

// Client 需要模式化传输实现 request_relation。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// Execute 对齐 user_follow_del.rs:46-73：relation body + headers → POST /v1/unfollow。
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
		Path:    "/v1/unfollow",
		Method:  http.MethodPost,
		Params:  map[string]string{"dfid": id.DFID},
		Body:    body,
		Headers: socialkit.RelationHeaders(id, "relationuser.kugou.com"),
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
