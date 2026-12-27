// Package video_detail 实现 MV 详情端点（上游 module/video_detail.rs）。
package video_detail

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"time"

	"probe/api"
	"probe/api/videokit"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpVideoDetail,
		SnakeName:  "video_detail",
		Upstream:   "module/video_detail.rs",
		OriginHint: "gateway.kugou.com /v1/video (x-router kmr.service.kugou.com)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "video_detail 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "video_detail 缺少模式化传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 video_detail.rs:7-10（deny_unknown_fields）。
type Query struct {
	ID string
}

// Client 需要 request_video_detail 的清空默认值传输（apiutil.Client 天然满足）。
type Client interface {
	RequestClearDefaults(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// 测试缝：秒级时钟。
var nowSeconds = func() uint64 { return uint64(time.Now().Unix()) }

// buildBody 对齐 video_detail.rs:193-209：鉴权字段全在签名 JSON body 里，
// 请求走 clear_defaults（URL 无默认参数）。
func buildBody(id apiutil.Identity, q Query, now uint64) ([]byte, error) {
	sum := md5.Sum([]byte(id.DFID + id.MID))
	uuid := hex.EncodeToString(sum[:])
	body, err := json.Marshal(map[string]any{
		"appid":           3116,
		"clientver":       11440,
		"clienttime":      now,
		"mid":             id.MID,
		"uuid":            uuid,
		"dfid":            id.DFID,
		"token":           id.Token,
		"key":             apiutil.TimestampKey(now),
		"show_resolution": 1,
		"data":            []map[string]any{{"video_id": q.ID}},
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return body, nil
}

// Execute 对齐 video_detail.rs:191-221：request_video_detail（clear_defaults）→ Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]videokit.Video, error) {
	body, err := buildBody(id, q, nowSeconds())
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v1/video",
		Router: "kmr.service.kugou.com",
		Method: http.MethodPost,
		Body:   body,
	}
	raw, rerr := client.RequestClearDefaults(ctx, id, ep)
	if rerr != nil {
		return nil, apierr.Coerce(rerr)
	}
	return Convert(raw)
}
