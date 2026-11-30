package playlist_detail

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpPlaylistDetail,
		SnakeName:  "playlist_detail",
		Upstream:   "module/playlist_detail.rs",
		OriginHint: "pubsongs.kugou.com",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "playlist_detail 查询类型不匹配")
			}
			dto, apiErr := Execute(ctx, c, id, *query)
			if apiErr != nil {
				return nil, apiErr
			}
			return dto, nil
		},
	})
}

// Query 对齐 playlist_detail.rs:99-103。
type Query struct {
	GlobalIDs []string
}

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// 上游 client.request(host=pubsongs.kugou.com) 直接指定目标 host，用 Endpoint.Host。
const pubSongsHost = "pubsongs.kugou.com"

type collection struct {
	GlobalCollectionID string `json:"global_collection_id"`
}

type requestBody struct {
	Data   []collection `json:"data"`
	UserID uint64       `json:"userid"`
	Token  string       `json:"token"`
}

func buildBody(id apiutil.Identity, q Query) ([]byte, *apierr.ApiError) {
	data := make([]collection, 0, len(q.GlobalIDs))
	for _, gid := range q.GlobalIDs {
		data = append(data, collection{GlobalCollectionID: gid})
	}
	b, err := json.Marshal(requestBody{Data: data, UserID: id.UserID, Token: id.Token})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return b, nil
}

// Execute 对齐 playlist_detail.rs:168-204：校验 global_ids → 请求 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]PlaylistDetail, *apierr.ApiError) {
	if len(q.GlobalIDs) == 0 || len(q.GlobalIDs) > 100 {
		return nil, apierr.New(apierr.KindInput, "公开歌单标识无效")
	}
	for _, gid := range q.GlobalIDs {
		if gid == "" || len(gid) > 256 || strings.Contains(gid, ",") {
			return nil, apierr.New(apierr.KindInput, "公开歌单标识无效")
		}
	}
	body, apiErr := buildBody(id, q)
	if apiErr != nil {
		return nil, apiErr
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v3/get_list_info",
		Router: pubSongsHost,
		Method: http.MethodPost,
		Body:   body,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, asApiError(err)
	}
	return Convert(raw)
}

func u64String(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
