// Package commentwrite 对齐上游 crates/echo-api/src/util/comment_write.rs：
// 5 个评论写端点（music/album/playlist send、floor reply、music del）共享的
// 入参、资源解析、提交与响应转换。本包不注册 operation。
//
// 纪律：认证在 query（key 时间戳证明 + clienttoken）；成功只代表「已受理」，
// 绝不合成 created ID，也不推断平台审核结果；错误/日志不写 token/URL。
package commentwrite

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"probe/api/comment"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// Query 对齐 comment_write.rs:13-32（deny_unknown_fields）。
type Query struct {
	Code          string
	Resource      comment.Resource
	ID            string
	MixSongID     *uint64
	Name          string
	Content       string
	Images        []Attachment
	CommentID     string
	ThreadID      string
	ParentID      string
	ReplyUserName string
	ReplyContent  string
}

// Attachment 对齐 comment_write.rs:35-42：评论配图引用。url 必须是 BSS 评论图
// CDN，宽高必须已知；mark/scalable 是协议固定值。
type Attachment struct {
	URL      string `json:"url"`
	Width    uint32 `json:"width"`
	Height   uint32 `json:"height"`
	Mark     uint8  `json:"mark"`
	Scalable bool   `json:"scalable"`
}

// Acknowledgement 对齐 comment_write.rs:35-38：只表示已受理。
type Acknowledgement struct {
	Accepted bool `json:"accepted"`
}

// Client 需要列表解析（RequestEndpoint）与评论写（RequestComment）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestComment(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

var _ Client = (*apiutil.Client)(nil)

// timestampSecret 对齐 comment_write.rs:66-71 的 3116LnT6xpN3khm36zse0QzvmgTZ3waWdRSA11440（与
// apiutil.TimestampKey 同一协议常量）。原样保留，不展开/替换。
const timestampSecret = "3116LnT6xpN3khm36zse0QzvmgTZ3waWdRSA11440"

// proof 对齐 comment_write.rs:66-71：md5(secret + time + mid + body原文)。
func proof(unix, mid, body string) string {
	digest := md5.Sum([]byte(timestampSecret + unix + mid + body))
	return hex.EncodeToString(digest[:])
}

// submitBody 对齐 comment_write.rs:72-82 的 mode=0 body。
func submitBody(content string, albumAudioID *uint64, images []Attachment) ([]byte, error) {
	if images == nil {
		images = []Attachment{}
	}
	type data struct {
		Content      string       `json:"content"`
		AlbumAudioID *uint64      `json:"album_audio_id,omitempty"`
		Images       []Attachment `json:"images"`
	}
	type payload struct {
		Data data `json:"data"`
	}
	b, err := json.Marshal(payload{Data: data{Content: content, AlbumAudioID: albumAudioID, Images: images}})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return b, nil
}

// Convert 对齐 comment_write.rs:37-65：status==1 且 err_code 缺失/为 0 才算受理。
func Convert(raw []byte) (*Acknowledgement, error) {
	var wire struct {
		Status  *uint32 `json:"status"`
		ErrCode *int64  `json:"err_code"`
		Message string  `json:"message"`
		Msg     string  `json:"msg"`
	}
	if err := jsonutil.Decode(raw, &wire); err != nil {
		return nil, apierr.Decode()
	}
	if wire.Status == nil || *wire.Status != 1 || (wire.ErrCode != nil && *wire.ErrCode != 0) {
		code := int64(0)
		if wire.ErrCode != nil {
			code = *wire.ErrCode
		}
		failure := apierr.Business(code)
		if wire.Message != "" {
			failure.Message = wire.Message
		} else if wire.Msg != "" {
			failure.Message = wire.Msg
		}
		return nil, failure
	}
	return &Acknowledgement{Accepted: true}, nil
}

// Execute 对齐 comment_write.rs:88-157：登录/内容/标识校验 → 资源解析（按需先读列表）
// → submitResolved。mode: 0=send，1=reply，2=del。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query, mode uint8) (*Acknowledgement, error) {
	if id.UserID == 0 {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录后再评论")
	}
	q.Content = strings.TrimSpace(q.Content)
	if len(q.Images) > 9 || (mode != 0 && len(q.Images) > 0) || !validImages(q.Images) {
		return nil, apierr.New(apierr.KindInput, "评论图片无效")
	}
	if mode != 2 && ((q.Content == "" && len(q.Images) == 0) || utf8.RuneCountInString(q.Content) > 200) {
		return nil, apierr.New(apierr.KindInput, "评论不能为空，且最多 200 字")
	}
	if mode == 2 && q.CommentID == "" {
		return nil, apierr.New(apierr.KindInput, "评论标识无效")
	}
	if mode == 1 && q.ThreadID == "" {
		return nil, apierr.New(apierr.KindInput, "回复楼层无效")
	}

	resolveMusic := (mode == 0 && q.Resource == comment.ResourceMusic) ||
		(mode == 2 && q.ID == "" && q.MixSongID != nil)
	if resolveMusic || (mode < 2 && q.Name == "") {
		if err := resolveAndFill(ctx, client, id, &q, mode, resolveMusic); err != nil {
			return nil, err
		}
	}
	return submitResolved(ctx, client, id, q, mode)
}

// validImages 对齐 comment_write.rs:104-111：只接受 BSS 评论图 CDN 的已知尺寸
// 引用，mark=1、scalable=true。
func validImages(images []Attachment) bool {
	for _, image := range images {
		if !strings.HasPrefix(image.URL, "https://cmtimgbssdl.kugou.com/") ||
			image.Width == 0 || image.Height == 0 || image.Mark != 1 || !image.Scalable {
			return false
		}
	}
	return true
}

// resolveAndFill 对齐 comment_write.rs:120-151：读一页评论列表来补齐 childrenid/name。
func resolveAndFill(ctx context.Context, client Client, id apiutil.Identity, q *Query, mode uint8, resolveMusic bool) error {
	resource := q.Resource
	if resolveMusic {
		resource = comment.ResourceMusic
	}
	lookupID := q.ID
	if resolveMusic {
		if q.MixSongID == nil {
			return apierr.New(apierr.KindInput, "歌曲标识无效")
		}
		lookupID = strconv.FormatUint(*q.MixSongID, 10)
	}
	cq := comment.Query{ID: lookupID, Page: 1, PageSize: 1, Resource: &resource, Code: q.Code}
	if mode == 1 {
		tid := q.ThreadID
		cq.ThreadID = &tid
		cq.MixSongID = q.MixSongID
	}
	fetchMode := uint8(0)
	if mode == 1 {
		fetchMode = 3
	}
	resolved, err := comment.Fetch(ctx, client, id, cq, resource, fetchMode)
	if err != nil {
		return err
	}
	if resolveMusic {
		q.ID = resolved.ResourceID
		if q.ID == "" && len(resolved.Comments) > 0 {
			q.ID = resolved.Comments[0].ResourceID
		}
	}
	if q.Name == "" && len(resolved.Comments) > 0 {
		first := resolved.Comments[0]
		if first.ResourceName != "" {
			q.Name = first.ResourceName
		} else {
			q.Name = first.DisplayText
		}
	}
	return nil
}

// SubmitResolved 暴露 comment_write.rs:159-266 的 submit_resolved：调用方已按
// 资源自身协议解析好 childrenid/name 后直接提交（弹幕端点即此路径，不会走
// 歌曲评论池二次解析）。mode: 0=send，1=reply，2=del。
func SubmitResolved(ctx context.Context, client Client, id apiutil.Identity, q Query, mode uint8) (*Acknowledgement, error) {
	return submitResolved(ctx, client, id, q, mode)
}

// submitResolved 对齐 comment_write.rs:159-266：commentsv3/add / commentsv2/reply /
// commentsv2/delcomment 的公共装配。
func submitResolved(ctx context.Context, client Client, id apiutil.Identity, q Query, mode uint8) (*Acknowledgement, error) {
	if q.ID == "" {
		return nil, apierr.New(apierr.KindInput, "评论资源无效")
	}
	unix := uint64(time.Now().Unix())
	t := strconv.FormatUint(unix, 10)
	route := "commentsv3/add"
	switch mode {
	case 1:
		route = "commentsv2/reply"
	case 2:
		route = "commentsv2/delcomment"
	}
	code := q.Code
	if code == "" {
		code = q.Resource.Code()
	}
	params := map[string]string{
		"r":           route,
		"code":        code,
		"childrenid":  q.ID,
		"kugouid":     strconv.FormatUint(id.UserID, 10),
		"ver":         "6",
		"clienttoken": id.Token,
		"appid":       "3116",
		"clientver":   "11440",
		"mid":         id.MID,
		"clienttime":  t,
		"uuid":        id.UUID,
		"dfid":        id.DFID,
	}
	var body []byte
	var suffix string
	if mode == 0 {
		b, err := submitBody(q.Content, q.MixSongID, q.Images)
		if err != nil {
			return nil, err
		}
		body = b
		suffix = string(b)
	}
	params["key"] = proof(t, id.MID, suffix)
	if mode != 2 {
		params["childrenname"] = q.Name
	}
	if mode == 1 {
		if q.ReplyUserName != "" && q.ReplyContent != "" && !strings.Contains(q.Content, "//@") {
			q.Content = q.Content + "//@" + q.ReplyUserName + ":" + q.ReplyContent
		}
		params["content"] = q.Content
		params["tid"] = q.ThreadID
		if q.ParentID == "" || q.ParentID == "0" {
			params["is_t"] = "1"
		} else {
			params["is_t"] = "0"
		}
		if q.ParentID == "" {
			params["pid"] = "0"
		} else {
			params["pid"] = q.ParentID
		}
	} else if mode == 2 {
		params["cid"] = q.CommentID
		if q.ThreadID != "" {
			params["tid"] = q.ThreadID
		}
	}

	method := http.MethodPost
	if mode == 2 {
		method = http.MethodGet
	}
	ep := apiutil.Endpoint{
		Origin:  apiutil.OriginGateway,
		Path:    "/index.php",
		Router:  "m.comment.service.kugou.com",
		Method:  method,
		Params:  params,
		Body:    body,
		Headers: map[string]string{"Content-Type": "application/json; charset=UTF-8"},
	}
	raw, err := client.RequestComment(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
