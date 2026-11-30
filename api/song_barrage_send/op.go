// Package song_barrage_send 实现发送歌曲弹幕端点（上游 module/song_barrage_send.rs）。
package song_barrage_send

import (
	"context"
	"strings"
	"unicode/utf8"

	"probe/api"
	"probe/api/barrage"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpSongBarrageSend, SnakeName: "song_barrage_send",
		Upstream: "module/song_barrage_send.rs", OriginHint: "m.comment.service",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "song_barrage_send 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "song_barrage_send 传输客户端不支持指定请求模式")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 song_barrage_send.rs:13-19。
type Query struct {
	Hash    string
	Name    string
	Content string
}

// Client 只声明本端点用到的传输模式（apiutil.Client 天然满足）。
type Client interface {
	RequestComment(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// 运行期注册表传入的是 *apiutil.Client，必须满足本端点用到的传输模式。
var _ Client = (*apiutil.Client)(nil)

// Execute 对齐 song_barrage_send.rs:20-69：需登录、content≤100 字；先用 hash
// 拉一页解析 resource_id（严禁合成 ID），再走一次 commentsv3/add。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Acknowledgement, error) {
	content := strings.TrimSpace(q.Content)
	if id.UserID == 0 {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录后再发送弹幕")
	}
	if content == "" || utf8.RuneCountInString(content) > 100 {
		return nil, apierr.New(apierr.KindInput, "弹幕不能为空，且最多 100 字")
	}
	resolved, err := barrage.Fetch(ctx, client, id, barrage.ListQuery{
		Hash: q.Hash, Page: 1, PageSize: 1,
	}, commentCode, "歌曲弹幕标识或分页无效")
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
	raw, err := barrage.Submit(ctx, client, id, commentCode, resolved.ResourceID, name, content)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
