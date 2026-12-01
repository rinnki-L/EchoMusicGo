// Package video_url 对应上游 module/video_url.rs：按 hash 取 MV 视频直链（mp4）。
//
// 返回的 downurl 是 MP4 直链（ext=mp4），与 MyGo ui/video 的 H.264+AAC/MP4 播放匹配。
// URL 可能含签名，绝不写入日志/错误。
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
		Op:         api.OpVideoUrl,
		SnakeName:  "video_url",
		Upstream:   "module/video_url.rs",
		OriginHint: "trackermv.kugou.com /v2/interface/index",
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

// Query 对齐 video_url.rs:10-13。
type Query struct{ Hash string }

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

var _ Client = (*apiutil.Client)(nil)

// Execute 对齐 video_url.rs:59-89。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*VideoUrl, error) {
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
		return nil, err
	}
	return Convert(raw, q.Hash)
}
