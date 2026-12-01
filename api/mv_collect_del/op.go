// Package mv_collect_del 对应上游 module/mv_collect_del.rs：取消收藏 MV（cloud 协议）。
package mv_collect_del

import (
	"context"

	"probe/api"
	"probe/api/videocollect"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpMvCollectDel,
		SnakeName:  "mv_collect_del",
		Upstream:   "module/mv_collect_del.rs",
		OriginHint: "collectservice.kugou.com /v1/cancel_collect",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "mv_collect_del 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "mv_collect_del 缺少云传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 mv_collect_del.rs:11-14。
type Query struct{ ID uint64 }

type Client = videocollect.Client

var _ Client = (*apiutil.Client)(nil)

// Execute 取消收藏 MV。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*videocollect.Ack, error) {
	return videocollect.Execute(ctx, client, id, q.ID, true)
}
