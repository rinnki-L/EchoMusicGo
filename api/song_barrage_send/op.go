// Package song_barrage_send 实现歌曲弹幕发送（上游 module/song_barrage_send.rs）。
//
// 一条弹幕 = 先用 hash 读一页弹幕池解析 childrenid（不碰歌曲评论池），
// 再走 comment_write 的 commentsv3/add 单次提交。成功只代表平台已受理，
// 不代表审核通过；本包不做任何重试或结果推断。
package song_barrage_send

import (
	"context"
	"strings"
	"unicode/utf8"

	"probe/api"
	"probe/api/comment"
	"probe/api/commentwrite"
	"probe/api/song_barrage"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpSongBarrageSend, SnakeName: "song_barrage_send",
		Upstream: "module/song_barrage_send.rs", OriginHint: "m.comment.service.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "song_barrage_send 查询类型不匹配")
			}
			ec, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "传输客户端不支持评论请求")
			}
			return Execute(ctx, ec, id, *query)
		},
	})
}

// Query 对齐 song_barrage_send.rs:13-19（deny_unknown_fields）。
type Query struct {
	Hash    string
	Name    string
	Content string
}

// Client 需要弹幕池读取（RequestComment）与评论写（RequestComment）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestComment(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 song_barrage_send.rs:20-69：登录/内容校验 → 按 hash 解析弹幕池
// childrenid → 单次 commentsv3/add（code=articulossong）。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*commentwrite.Acknowledgement, error) {
	content := strings.TrimSpace(q.Content)
	if id.UserID == 0 {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录后再发送弹幕")
	}
	if content == "" || utf8.RuneCountInString(content) > 100 {
		return nil, apierr.New(apierr.KindInput, "弹幕不能为空，且最多 100 字")
	}
	resolved, err := song_barrage.Execute(ctx, client, id, song_barrage.Query{
		Hash: q.Hash, Page: 1, PageSize: 1,
	})
	if err != nil {
		return nil, err
	}
	if resolved.ResourceID == "" {
		return nil, apierr.New(apierr.KindBusiness, "无法根据 hash 解析歌曲弹幕标识")
	}
	name := q.Name
	if name == "" && len(resolved.Comments) > 0 {
		name = resolved.Comments[0].ResourceName
	}
	return commentwrite.SubmitResolved(ctx, client, id, commentwrite.Query{
		Resource: comment.ResourceMusic,
		Code:     "articulossong",
		ID:       resolved.ResourceID,
		Name:     name,
		Content:  content,
	}, 0)
}
