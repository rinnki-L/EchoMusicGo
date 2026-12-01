// Package video_privilege 对应上游 module/video_privilege.rs：视频版权/展示元数据
// （不是最终播放许可）。
package video_privilege

import (
	"context"
	"encoding/json"
	"net/http"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpVideoPrivilege,
		SnakeName:  "video_privilege",
		Upstream:   "module/video_privilege.rs",
		OriginHint: "media.store.kugou.com /v1/get_video_privilege",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "video_privilege 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 video_privilege.rs:9-12。
type Query struct{ Hash string }

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

var _ Client = (*apiutil.Client)(nil)

// Execute 对齐 video_privilege.rs:54-59。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]Row, error) {
	body, err := json.Marshal(map[string]any{
		"appid": 3116, "area_code": 1, "behavior": "play", "clientver": 11440,
		"dfid": id.DFID, "mid": id.MID,
		"resource": []map[string]any{{"hash": q.Hash, "id": 0, "name": ""}},
		"token":    id.Token, "userid": id.UserID, "vip": 0,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v1/get_video_privilege",
		Router: "media.store.kugou.com",
		Method: http.MethodPost,
		Body:   body,
	}
	raw, reqErr := client.RequestEndpoint(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw)
}
