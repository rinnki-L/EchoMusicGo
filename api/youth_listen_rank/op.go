// Package youth_listen_rank 对应上游 module/youth_listen_rank.rs：概念听歌排行
// （周/全部）。与账号听歌等级排行（youth_listen_level_rank）不同。
package youth_listen_rank

import (
	"context"

	"probe/api"
	"probe/api/youthkit"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpYouthListenRank,
		SnakeName:  "youth_listen_rank",
		Upstream:   "module/youth_listen_rank.rs",
		OriginHint: "listenservice.kugou.com /v3/get_list",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "youth_listen_rank 查询类型不匹配")
			}
			client, ok := c.(youthkit.Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "youth_listen_rank 缺少概念请求传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 youth_listen_rank.rs:13-17（deny_unknown_fields）。
type Query struct {
	Kind uint32
}

// Execute 对齐 youth_listen_rank.rs:155-174。
func Execute(ctx context.Context, client youthkit.Client, id apiutil.Identity, q Query) (*Page, error) {
	raw, apiErr := youthkit.Rank(ctx, client, id, q.Kind, "/v3/get_list")
	if apiErr != nil {
		return nil, apiErr
	}
	page, cerr := Convert(raw)
	if cerr != nil {
		return nil, cerr
	}
	return page, nil
}
