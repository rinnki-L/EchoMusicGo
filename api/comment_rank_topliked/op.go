// Package comment_rank_topliked 实现评论「最热」排行（上游 module/comment_rank_topliked.rs）。
package comment_rank_topliked

import (
	"context"

	"probe/api"
	"probe/api/comment"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpCommentRankTopliked, SnakeName: "comment_rank_topliked",
		Upstream: "module/comment_rank_topliked.rs", OriginHint: "m.comment.service.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "comment_rank_topliked 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 与评论排行共用 comment.RankQuery。
type Query = comment.RankQuery

// Execute 对齐 comment_rank_topliked.rs:9-13：GET /r/v1/rank/topliked。
func Execute(ctx context.Context, client comment.Client, id apiutil.Identity, q Query) (*comment.Page, error) {
	return comment.FetchRank(ctx, client, id, q, "/r/v1/rank/topliked")
}
