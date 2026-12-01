// Package comment_playlist_send 对应上游 module/comment_playlist_send.rs：复用 api/commentwrite 的评论写协议。
package comment_playlist_send

import (
	"context"

	"probe/api"
	"probe/api/comment"
	"probe/api/commentwrite"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpCommentPlaylistSend,
		SnakeName:  "comment_playlist_send",
		Upstream:   "module/comment_playlist_send.rs",
		OriginHint: "m.comment.service.kugou.com /index.php",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "comment_playlist_send 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "comment_playlist_send 传输客户端不支持评论写")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐上游 comment_write::Query（本端点原样使用）。
type Query = commentwrite.Query

// Client 需要列表解析与评论写（*apiutil.Client 天然满足）。
type Client = commentwrite.Client

var _ Client = (*apiutil.Client)(nil)

// Execute 调用共享评论写协议（mode=0）。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*commentwrite.Acknowledgement, error) {
	q.Resource = comment.ResourcePlaylist
	return commentwrite.Execute(ctx, client, id, q, 0)
}
