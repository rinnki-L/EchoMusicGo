// Package song_barrage 实现歌曲弹幕读取（上游 module/song_barrage.rs）。
//
// 与歌曲评论分开：弹幕用歌曲 hash 作 extdata 解析弹幕池 childrenid，
// code 固定 articulossong；请求走 request_comment（时间戳自证、无 Android
// 签名）。响应与评论列表同构，解码复用 api/comment.Convert。
package song_barrage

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

func init() {
	api.Register(api.Entry{
		Op: api.OpSongBarrage, SnakeName: "song_barrage",
		Upstream: "module/song_barrage.rs", OriginHint: "m.comment.service.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "song_barrage 查询类型不匹配")
			}
			ec, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "传输客户端不支持评论请求")
			}
			return Execute(ctx, ec, id, *query)
		},
	})
}

// Query 对齐 song_barrage.rs:11-17（deny_unknown_fields）。
type Query struct {
	Hash     string
	Page     uint32
	PageSize uint32
}

// Client 需要评论列表传输（RequestComment）。
type Client interface {
	RequestComment(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// 测试缝：秒级时钟（上游 request::unix_seconds）。
var nowSeconds = func() uint64 { return uint64(time.Now().Unix()) }

// Execute 对齐 song_barrage.rs:19-56：校验 hash/分页 → 组装弹幕池参数 →
// GET /index.php → comment.Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*comment.Page, error) {
	if !apivalidate.Hash32(q.Hash) || q.Page == 0 || q.PageSize == 0 {
		return nil, apierr.New(apierr.KindInput, "歌曲弹幕标识或分页无效")
	}
	t := nowSeconds()
	params := map[string]string{
		"r":           "comments/getCommentWithLike",
		"code":        "articulossong",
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
