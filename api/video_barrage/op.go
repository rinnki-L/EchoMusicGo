// Package video_barrage 实现 MV 弹幕列表端点（上游 module/video_barrage.rs）。
package video_barrage

import (
	"context"

	"probe/api"
	"probe/api/barrage"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpVideoBarrage, SnakeName: "video_barrage",
		Upstream: "module/video_barrage.rs", OriginHint: "m.comment.service",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "video_barrage 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "video_barrage 传输客户端不支持指定请求模式")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 video_barrage.rs:11-17。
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

// Execute 对齐 video_barrage.rs:19-59：MV 弹幕池用自带 code 与时间戳证明。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Page, error) {
	raw, err := barrage.FetchBytes(ctx, client, id, barrage.ListQuery{
		Hash: q.Hash, Page: q.Page, PageSize: q.PageSize,
	}, commentCode, "视频弹幕标识或分页无效")
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
