package user_follow_message

import (
	"context"
	"fmt"
	"net/http"

	"probe/api"
	"probe/api/cloudlist"
	"probe/api/socialkit"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserFollowMessage,
		SnakeName:  "user_follow_message",
		Upstream:   "module/user_follow_message.rs",
		OriginHint: "gateway.kugou.com /msg.mobile/v3/msgtag/history",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_follow_message 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 user_follow_message.rs:14-18（deny_unknown_fields）。
type Query struct {
	Target uint64
	Tag    *string
}

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 user_follow_message.rs:132-152：账号/目标校验 → 单 tag 读或双向合并。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*History, error) {
	if apiErr := socialkit.RequireAccount(id); apiErr != nil {
		return nil, apiErr
	}
	if apiErr := cloudlist.ValidID(q.Target); apiErr != nil {
		return nil, apiErr
	}
	if q.Tag != nil && *q.Tag != "" {
		return read(ctx, client, id, *q.Tag)
	}
	incoming := fmt.Sprintf("chat:%d_%d", q.Target, id.UserID)
	outgoing := fmt.Sprintf("chat:%d_%d", id.UserID, q.Target)
	if incoming == outgoing {
		return read(ctx, client, id, incoming)
	}
	first, err := read(ctx, client, id, incoming)
	if err != nil {
		return nil, err
	}
	second, err := read(ctx, client, id, outgoing)
	if err != nil {
		return nil, err
	}
	return Merge(first, second), nil
}

// read 对齐 user_follow_message.rs:161-180：GET msgtag/history 并 Convert。
func read(ctx context.Context, client Client, id apiutil.Identity, tag string) (*History, error) {
	raw, err := client.RequestEndpoint(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/msg.mobile/v3/msgtag/history",
		Method: http.MethodGet,
		Params: map[string]string{
			"filter":   "1",
			"maxid":    "0",
			"pagesize": "30",
			"tag":      tag,
		},
	})
	if err != nil {
		return nil, err
	}
	history, apiErr := Convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return history, nil
}
