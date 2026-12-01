// Package mv_collect 对应上游 module/mv_collect.rs：收藏 MV（cloud 协议）。
package mv_collect

import (
	"context"

	"probe/api"
	"probe/api/videocollect"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpMvCollect,
		SnakeName:  "mv_collect",
		Upstream:   "module/mv_collect.rs",
		OriginHint: "collectservice.kugou.com /v1/collect",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "mv_collect 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "mv_collect 缺少云传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 mv_collect.rs:11-14。
type Query struct{ ID uint64 }

type Client = videocollect.Client

var _ Client = (*apiutil.Client)(nil)

// Execute 收藏 MV。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*videocollect.Ack, error) {
	return videocollect.Execute(ctx, client, id, q.ID, false)
}
