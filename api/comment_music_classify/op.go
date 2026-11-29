// Package comment_music_classify 实现评论端点（复用 api/comment 共享底座）。
package comment_music_classify

import (
	"context"

	"probe/api"
	"probe/api/comment"
	"probe/apiutil"
	"probe/apierr"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpCommentMusicClassify, SnakeName: "comment_music_classify",
		Upstream: "module/comment_music_classify.rs", OriginHint: "comment",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "comment_music_classify 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 comment.rs:24-42（复用 comment.Query 的字段集合）。
type Query struct {
	ID         string
	Page       uint32
	PageSize   uint32
	CategoryID *uint64
	HotWord    *string
	ThreadID   *string
}

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 构造 comment.Query 后调 comment.Fetch（resource=ResourceMusic, mode=1）。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*comment.Page, error) {
	cq := comment.Query{
		ID: q.ID, Page: q.Page, PageSize: q.PageSize,
		CategoryID: q.CategoryID, HotWord: q.HotWord, ThreadID: q.ThreadID,
	}
	return comment.Fetch(ctx, client, id, cq, comment.ResourceMusic, 1)
}
