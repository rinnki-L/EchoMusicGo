// Package barrage 提供歌曲/MV 弹幕端点共享的请求配方与响应转换
// （上游 util/comment.rs 的 Page、module/song_barrage.rs / video_barrage.rs、
// util/comment_write.rs:157-266 的 commentsv3/add）。
//
// 本包不注册 operation；两个 list 端点只差 code 与错误文案，两个 send 端点
// 分别复用 commentsv3/add（歌曲）与自带 comments/addcomment 参数（MV）。
package barrage

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"probe/api/apivalidate"
	"probe/apierr"
	"probe/apiutil"
)

// Client 只声明本管线用到的传输模式（apiutil.Client 天然满足）。
type Client interface {
	RequestComment(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// apiutil.Client 必须满足本包用到的传输模式。
var _ Client = (*apiutil.Client)(nil)

// ListQuery 对齐 song_barrage.rs:13-17 / video_barrage.rs:13-17。
type ListQuery struct {
	Hash     string
	Page     uint32
	PageSize uint32
}

// FetchBytes 对齐 song_barrage.rs:19-56 / video_barrage.rs:19-56：
// GET /index.php（x-router=m.comment.service.kugou.com），request_comment
// （时间戳自证、无默认参数、无 Android 签名）。返回原始响应字节。
func FetchBytes(ctx context.Context, client Client, id apiutil.Identity, q ListQuery, code, invalidMessage string) ([]byte, error) {
	if !apivalidate.Hash32(q.Hash) || q.Page == 0 || q.PageSize == 0 {
		return nil, apierr.New(apierr.KindInput, invalidMessage)
	}
	unix := uint64(time.Now().Unix())
	params := map[string]string{
		"r":           "comments/getCommentWithLike",
		"code":        code,
		"extdata":     q.Hash,
		"p":           strconv.FormatUint(uint64(q.Page), 10),
		"pagesize":    strconv.FormatUint(uint64(q.PageSize), 10),
		"kugouid":     strconv.FormatUint(id.UserID, 10),
		"ver":         "6",
		"clienttoken": id.Token,
		"appid":       "3116",
		"clientver":   "11440",
		"mid":         id.MID,
		"clienttime":  strconv.FormatUint(unix, 10),
		"key":         apiutil.TimestampKey(unix),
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
	return client.RequestComment(ctx, id, ep)
}

// Fetch 对齐 song_barrage.rs:57-59：解码为共享的评论 Page。
func Fetch(ctx context.Context, client Client, id apiutil.Identity, q ListQuery, code, invalidMessage string) (*Page, error) {
	raw, err := FetchBytes(ctx, client, id, q, code, invalidMessage)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}

// Submit 对齐 util/comment_write.rs:159-266 的 mode=0（commentsv3/add）：
// 认证在 query（key 时间戳证明 + clienttoken），body 原文进入证明。
// 只表示"已受理"，绝不合成/推断创建后的评论 ID。返回原始响应字节。
func Submit(ctx context.Context, client Client, id apiutil.Identity, code, childrenID, name, content string) ([]byte, error) {
	if childrenID == "" {
		return nil, apierr.New(apierr.KindInput, "评论资源无效")
	}
	unix := uint64(time.Now().Unix())
	body, err := submitBody(content)
	if err != nil {
		return nil, err
	}
	params := map[string]string{
		"r":           "commentsv3/add",
		"code":        code,
		"childrenid":  childrenID,
		"kugouid":     strconv.FormatUint(id.UserID, 10),
		"ver":         "6",
		"clienttoken": id.Token,
		"appid":       "3116",
		"clientver":   "11440",
		"mid":         id.MID,
		"clienttime":  strconv.FormatUint(unix, 10),
		"uuid":        id.UUID,
		"dfid":        id.DFID,
	}
	params["key"] = proof(strconv.FormatUint(unix, 10), id.MID, string(body))
	params["childrenname"] = name
	ep := apiutil.Endpoint{
		Origin:  apiutil.OriginGateway,
		Path:    "/index.php",
		Router:  "m.comment.service.kugou.com",
		Method:  http.MethodPost,
		Params:  params,
		Body:    body,
		Headers: map[string]string{"Content-Type": "application/json; charset=UTF-8"},
	}
	return client.RequestComment(ctx, id, ep)
}
