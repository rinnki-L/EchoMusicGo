package user_playlist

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
		Op:         api.OpUserPlaylist,
		SnakeName:  "user_playlist",
		Upstream:   "module/user_playlist.rs",
		OriginHint: "cloudlist.service.kugou.com",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_playlist 查询类型不匹配")
			}
			dto, apiErr := Execute(ctx, c, id, *query)
			if apiErr != nil {
				return nil, apiErr
			}
			return dto, nil
		},
	})
}

// Query 对齐 user_playlist.rs:135-140。
type Query struct {
	Page     uint32
	PageSize uint32
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足，测试注入假实现）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// cloudListHost 对齐 user_playlist.rs:249 的 host=cloudlist.service.kugou.com。
// 上游 client.request(host=...) 直接请求目标 host，对应 Endpoint.Host（非 x-router）。
const cloudListHost = "cloudlist.service.kugou.com"

// body 对齐 user_playlist.rs:217-225。body 构造保持纯函数语义。
type requestBody struct {
	UserID   uint64 `json:"userid"`
	Token    string `json:"token"`
	TotalVer uint32 `json:"total_ver"`
	Type     uint32 `json:"type"`
	Page     uint32 `json:"page"`
	PageSize uint32 `json:"pagesize"`
}

func buildBody(id apiutil.Identity, q Query) ([]byte, *apierr.ApiError) {
	b, err := json.Marshal(requestBody{
		UserID:   id.UserID,
		Token:    id.Token,
		TotalVer: 979,
		Type:     2,
		Page:     q.Page,
		PageSize: q.PageSize,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return b, nil
}

// Execute 对齐 user_playlist.rs:226-260：校验入参 → 请求 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*UserPlaylists, *apierr.ApiError) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	if q.Page == 0 || q.PageSize < 1 || q.PageSize > 200 {
		return nil, apierr.New(apierr.KindInput, "歌单分页参数无效")
	}
	body, err := buildBody(id, q)
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v7/get_all_list",
		Router: cloudListHost,
		Method: http.MethodPost,
		Params: map[string]string{
			"plat":   "1",
			"userid": uintString(id.UserID),
			"token":  id.Token,
		},
		Body: body,
	}
	raw, reqErr := client.RequestEndpoint(ctx, id, ep)
	if reqErr != nil {
		return nil, asApiError(reqErr)
	}
	return Convert(raw, q.Page, q.PageSize)
}

func uintString(v uint64) string {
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
