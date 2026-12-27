// Package comment_rank_newest 实现评论「最新」排行（上游 module/comment_rank_newest.rs）。
package comment_rank_newest

import (
	"context"

	"probe/api"
	"probe/api/comment"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpCommentRankNewest, SnakeName: "comment_rank_newest",
		Upstream: "module/comment_rank_newest.rs", OriginHint: "m.comment.service.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "comment_rank_newest 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query = comment.RankQuery

// Execute 对齐 comment_rank_newest.rs:9-13：GET /r/v1/rank/newest。
func Execute(ctx context.Context, client comment.Client, id apiutil.Identity, q Query) (*comment.Page, error) {
	return comment.FetchRank(ctx, client, id, q, "/r/v1/rank/newest")
}
