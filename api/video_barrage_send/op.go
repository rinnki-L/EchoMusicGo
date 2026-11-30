// Package video_barrage_send 实现发送 MV 弹幕端点（上游 module/video_barrage_send.rs）。
package video_barrage_send

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"probe/api"
	"probe/api/barrage"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpVideoBarrageSend, SnakeName: "video_barrage_send",
		Upstream: "module/video_barrage_send.rs", OriginHint: "m.comment.service",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "video_barrage_send 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "video_barrage_send 传输客户端不支持指定请求模式")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 video_barrage_send.rs:10-16。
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

// Execute 对齐 video_barrage_send.rs:17-66：先用 hash 解析 childrenid，
// 再走一次 GET comments/addcomment（MV 自带参数集，无 body/时间戳）。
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
	}, videoCode, "视频弹幕标识或分页无效")
	if err != nil {
		return nil, err
	}
	if resolved.ResourceID == "" {
		return nil, apierr.New(apierr.KindBusiness, "无法根据 hash 解析视频弹幕标识")
	}
	params := map[string]string{
		"r":            "comments/addcomment",
		"code":         videoCode,
		"childrenid":   resolved.ResourceID,
		"childrenname": q.Name,
		"ver":          "1.02",
		"content":      content,
		"clientver":    "11440",
		"mid":          id.MID,
		"clienttoken":  id.Token,
		"kugouid":      strconv.FormatUint(id.UserID, 10),
		"appid":        "3116",
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/index.php",
		Router: "m.comment.service.kugou.com",
		Method: http.MethodGet,
		Params: params,
	}
	raw, reqErr := client.RequestComment(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw)
}
