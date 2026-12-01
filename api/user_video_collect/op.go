// Package user_video_collect 对应上游 module/user_video_collect.rs：当前账号收藏的 MV 列表。
package user_video_collect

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
		Op:         api.OpUserVideoCollect,
		SnakeName:  "user_video_collect",
		Upstream:   "module/user_video_collect.rs",
		OriginHint: "gateway.kugou.com /collectservice/v2/collect_list_mixvideo",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_video_collect 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 user_video_collect.rs:11-15。
type Query struct {
	Page     uint32
	PageSize uint32
}

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

var _ Client = (*apiutil.Client)(nil)

// Execute 对齐 user_video_collect.rs:332-357。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*VideoPage, error) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	if q.Page == 0 || q.PageSize < 1 || q.PageSize > 100 {
		return nil, apierr.New(apierr.KindInput, "收藏视频分页参数无效")
	}
	body, err := json.Marshal(map[string]any{
		"userid": id.UserID, "token": id.Token, "page": q.Page, "pagesize": q.PageSize,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/collectservice/v2/collect_list_mixvideo",
		Method: http.MethodPost,
		Params: map[string]string{"plat": "1"},
		Body:   body,
	}
	raw, reqErr := client.RequestEndpoint(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw, q.Page, q.PageSize)
}
