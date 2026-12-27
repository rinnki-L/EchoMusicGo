// Package video_url 实现 MV 取址端点（上游 module/video_url.rs）。
package video_url

import (
	"context"
	"net/http"

	"probe/api"
	"probe/api/apivalidate"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpVideoURL,
		SnakeName:  "video_url",
		Upstream:   "module/video_url.rs",
		OriginHint: "gateway.kugou.com /v2/interface/index (x-router trackermv.kugou.com)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "video_url 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 video_url.rs:8-11。
type Query struct {
	Hash string
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 video_url.rs:57-90：hash 校验 → 明文 GET → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*VideoURL, error) {
	if !apivalidate.Hash32(q.Hash) {
		return nil, apierr.New(apierr.KindInput, "视频hash无效")
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v2/interface/index",
		Router: "trackermv.kugou.com",
		Method: http.MethodGet,
		Params: map[string]string{
			"backupdomain": "1",
			"cmd":          "123",
			"ext":          "mp4",
			"ismp3":        "0",
			"hash":         q.Hash,
			"pid":          "1",
			"type":         "1",
			"key":          apiutil.TrackerKey(q.Hash, id.MID, id.UserID),
		},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, apierr.Coerce(err)
	}
	return Convert(raw, q.Hash)
}
