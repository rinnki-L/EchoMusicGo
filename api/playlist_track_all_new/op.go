package playlist_track_all_new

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
		Op:         api.OpPlaylistTrackAllNew,
		SnakeName:  "playlist_track_all_new",
		Upstream:   "module/playlist_track_all_new.rs",
		OriginHint: "cloudlist.service.kugou.com",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "playlist_track_all_new 查询类型不匹配")
			}
			dto, apiErr := Execute(ctx, c, id, *query)
			if apiErr != nil {
				return nil, apiErr
			}
			return dto, nil
		},
	})
}

// Query 对齐 playlist_track_all_new.rs:89-95。
type Query struct {
	CloudListID uint64
	Page        uint32
	PageSize    uint32
}

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// 上游 client.request(host=cloudlist.service.kugou.com) 直接指定目标 host。
const cloudListHost = "cloudlist.service.kugou.com"

type requestBody struct {
	ListID      uint64 `json:"listid"`
	UserID      uint64 `json:"userid"`
	Type        uint32 `json:"type"`
	Page        uint32 `json:"page"`
	PageSize    uint32 `json:"pagesize"`
	AreaCode    uint32 `json:"area_code"`
	AllPlatform uint32 `json:"allplatform"`
	ShowCover   uint32 `json:"show_cover"`
	Token       string `json:"token"`
}

func buildBody(id apiutil.Identity, q Query) ([]byte, *apierr.ApiError) {
	b, err := json.Marshal(requestBody{
		ListID:      q.CloudListID,
		UserID:      id.UserID,
		Type:        0,
		Page:        q.Page,
		PageSize:    q.PageSize,
		AreaCode:    1,
		AllPlatform: 1,
		ShowCover:   1,
		Token:       id.Token,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return b, nil
}

// Execute 对齐 playlist_track_all_new.rs:218-251。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*CloudPlaylistTracks, *apierr.ApiError) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	if q.CloudListID == 0 || q.Page == 0 || q.PageSize < 1 || q.PageSize > 300 {
		return nil, apierr.New(apierr.KindInput, "云歌单分页参数无效")
	}
	body, apiErr := buildBody(id, q)
	if apiErr != nil {
		return nil, apiErr
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v4/get_list_all_file_v3",
		Router: cloudListHost,
		Method: http.MethodPost,
		Body:   body,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, asApiError(err)
	}
	return Convert(raw)
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
