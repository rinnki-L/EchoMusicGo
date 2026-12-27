// Package video_barrage_send 实现 MV / 视频弹幕发送（上游 module/video_barrage_send.rs）。
//
// 先用视频 hash 读一页弹幕池解析 childrenid，再单次 comments/addcomment
// 提交。acceptance 不是审核结果，本包不做重试。
package video_barrage_send

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"probe/api"
	"probe/api/commentwrite"
	"probe/api/video_barrage"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpVideoBarrageSend, SnakeName: "video_barrage_send",
		Upstream: "module/video_barrage_send.rs", OriginHint: "m.comment.service.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "video_barrage_send 查询类型不匹配")
			}
			ec, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "传输客户端不支持评论请求")
			}
			return Execute(ctx, ec, id, *query)
		},
	})
}

// Query 对齐 video_barrage_send.rs:10-16（deny_unknown_fields）。
type Query struct {
	Hash    string
	Name    string
	Content string
}

// Client 需要评论列表传输（RequestComment）。
type Client interface {
	RequestComment(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 video_barrage_send.rs:17-65：登录/内容校验 → 按 hash 解析视频
// 弹幕池 childrenid → 单次 comments/addcomment（无 key 证明，参数逐项对齐）。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*commentwrite.Acknowledgement, error) {
	content := strings.TrimSpace(q.Content)
	if id.UserID == 0 {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录后再发送弹幕")
	}
	if content == "" || utf8.RuneCountInString(content) > 100 {
		return nil, apierr.New(apierr.KindInput, "弹幕不能为空，且最多 100 字")
	}
	resolved, err := video_barrage.Execute(ctx, client, id, video_barrage.Query{
		Hash: q.Hash, Page: 1, PageSize: 1,
	})
	if err != nil {
		return nil, err
	}
	if resolved.ResourceID == "" {
		return nil, apierr.New(apierr.KindBusiness, "无法根据 hash 解析视频弹幕标识")
	}
	params := map[string]string{
		"r":            "comments/addcomment",
		"code":         "db3664c219a6e350b00ab08d7f723a79",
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
	raw, err := client.RequestComment(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return commentwrite.Convert(raw)
}
