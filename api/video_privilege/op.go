// Package video_privilege 实现 MV 权限元数据端点（上游 module/video_privilege.rs）。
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
		OriginHint: "gateway.kugou.com /v1/get_video_privilege (x-router media.store.kugou.com)",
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

// Query 对齐 video_privilege.rs:8-11。
type Query struct {
	Hash string
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// buildBody 对齐 video_privilege.rs:49-71。
func buildBody(id apiutil.Identity, hash string) ([]byte, error) {
	body, err := json.Marshal(map[string]any{
		"appid":     3116,
		"area_code": 1,
		"behavior":  "play",
		"clientver": 11440,
		"dfid":      id.DFID,
		"mid":       id.MID,
		"resource":  []map[string]any{{"hash": hash, "id": 0, "name": ""}},
		"token":     id.Token,
		"userid":    id.UserID,
		"vip":       0,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return body, nil
}

// Execute 对齐 video_privilege.rs:49-72：POST 明文 body → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]Row, error) {
	body, err := buildBody(id, q.Hash)
	if err != nil {
		return nil, err
	}
	raw, rerr := client.RequestEndpoint(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v1/get_video_privilege",
		Router: "media.store.kugou.com",
		Method: http.MethodPost,
		Body:   body,
	})
	if rerr != nil {
		return nil, apierr.Coerce(rerr)
	}
	return Convert(raw)
}
