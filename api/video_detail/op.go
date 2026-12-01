// Package video_detail 对应上游 module/video_detail.rs：MV 详情（含多编码/多分辨率）。
package video_detail

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpVideoDetail,
		SnakeName:  "video_detail",
		Upstream:   "module/video_detail.rs",
		OriginHint: "kmr.service.kugou.com /v1/video",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "video_detail 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "video_detail 传输客户端不支持 clear_defaults")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 video_detail.rs:8-11。
type Query struct{ ID string }

// Client 需要 clear_defaults 传输（request_video_detail；*apiutil.Client 天然满足）。
type Client interface {
	RequestClearDefaults(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

var _ Client = (*apiutil.Client)(nil)

// Execute 对齐 video_detail.rs:304-336。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]Video, error) {
	now := time.Now().Unix()
	uuid := fmt.Sprintf("%x", md5.Sum([]byte(id.DFID+id.MID)))
	body, err := json.Marshal(map[string]any{
		"appid": 3116, "clientver": 11440, "clienttime": now, "mid": id.MID,
		"uuid": uuid, "dfid": id.DFID, "token": id.Token,
		"key":             apiutil.TimestampKey(uint64(now)),
		"show_resolution": 1,
		"data":            []map[string]any{{"video_id": q.ID}},
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v1/video",
		Router: "kmr.service.kugou.com",
		Method: http.MethodPost,
		Body:   body,
	}
	raw, reqErr := client.RequestClearDefaults(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw)
}
