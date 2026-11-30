// Package song_barrage 实现歌曲弹幕列表端点（上游 module/song_barrage.rs）。
package song_barrage

import (
	"context"

	"probe/api"
	"probe/api/barrage"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpSongBarrage, SnakeName: "song_barrage",
		Upstream: "module/song_barrage.rs", OriginHint: "m.comment.service",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "song_barrage 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "song_barrage 传输客户端不支持指定请求模式")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 song_barrage.rs:11-17：hash 解析 childrenid，与 mixsongid 无关。
type Query struct {
	Hash     string
	Page     uint32
	PageSize uint32
}

// Client 只声明本端点用到的传输模式（apiutil.Client 天然满足）。
type Client interface {
	RequestComment(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// 运行期注册表传入的是 *apiutil.Client，必须满足本端点用到的传输模式。
var _ Client = (*apiutil.Client)(nil)

// Execute 对齐 song_barrage.rs:19-59：hash 32hex + 分页校验后走共享的
// comments/getCommentWithLike 配方。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Page, error) {
	raw, err := barrage.FetchBytes(ctx, client, id, barrage.ListQuery{
		Hash: q.Hash, Page: q.Page, PageSize: q.PageSize,
	}, commentCode, "歌曲弹幕标识或分页无效")
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
