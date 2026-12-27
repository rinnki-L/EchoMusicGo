// Package video_barrage 实现 MV / 视频弹幕读取（上游 module/video_barrage.rs）。
//
// 协议与歌曲弹幕同构，但弹幕池 code 是 MV 专用常量；响应解码复用
// api/comment.Convert。
package video_barrage

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"probe/api"
	"probe/api/apivalidate"
	"probe/api/comment"
	"probe/apierr"
	"probe/apiutil"
)

// videoBarrageCode 对齐 video_barrage.rs:26 的固定弹幕池 code。
const videoBarrageCode = "db3664c219a6e350b00ab08d7f723a79"

func init() {
	api.Register(api.Entry{
		Op: api.OpVideoBarrage, SnakeName: "video_barrage",
		Upstream: "module/video_barrage.rs", OriginHint: "m.comment.service.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "video_barrage 查询类型不匹配")
			}
			ec, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "传输客户端不支持评论请求")
			}
			return Execute(ctx, ec, id, *query)
		},
	})
}

// Query 对齐 video_barrage.rs:11-17。
type Query struct {
	Hash     string
	Page     uint32
	PageSize uint32
}

// Client 需要评论列表传输（RequestComment）。
type Client interface {
	RequestComment(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// 测试缝：秒级时钟。
var nowSeconds = func() uint64 { return uint64(time.Now().Unix()) }

// Execute 对齐 video_barrage.rs:19-56：视频弹幕池读取。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*comment.Page, error) {
	if !apivalidate.Hash32(q.Hash) || q.Page == 0 || q.PageSize == 0 {
		return nil, apierr.New(apierr.KindInput, "视频弹幕标识或分页无效")
	}
	t := nowSeconds()
	params := map[string]string{
		"r":           "comments/getCommentWithLike",
		"code":        videoBarrageCode,
		"extdata":     q.Hash,
		"p":           strconv.FormatUint(uint64(q.Page), 10),
		"pagesize":    strconv.FormatUint(uint64(q.PageSize), 10),
		"kugouid":     strconv.FormatUint(id.UserID, 10),
		"ver":         "6",
		"clienttoken": id.Token,
		"appid":       "3116",
		"clientver":   "11440",
		"mid":         id.MID,
		"clienttime":  strconv.FormatUint(t, 10),
		"key":         apiutil.TimestampKey(t),
		"uuid":        id.UUID,
		"dfid":        id.DFID,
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
	return comment.Convert(raw)
}
