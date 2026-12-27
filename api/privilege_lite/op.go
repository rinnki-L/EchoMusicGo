// Package privilege_lite 实现歌曲各档音质权限批量查询端点（上游 module/privilege_lite.rs）。
//
// GET /v2/get_res_privilege/lite 走网关 origin + x-router media.store.kugou.com，
// POST JSON body（body 参与 Android 签名，字段顺序与上游逐字一致）。数据源是
// mediastore 响应，权益码与编码文件是并列事实，不据此推断可播放/免费/VIP。
package privilege_lite

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"probe/api"
	"probe/api/apivalidate"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpPrivilegeLite,
		SnakeName:  "privilege_lite",
		Upstream:   "module/privilege_lite.rs",
		OriginHint: "gateway.kugou.com /v2/get_res_privilege/lite (x-router media.store.kugou.com)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "privilege_lite 查询类型不匹配")
			}
			result, err := Execute(ctx, c, id, *query)
			if err != nil {
				return nil, err
			}
			return result, nil
		},
	})
}

// ResourceQuery 对齐 privilege_lite.rs 的 ResourceQuery（deny_unknown_fields）：
// hash 必填，album_id 可选。
type ResourceQuery struct {
	Hash    string
	AlbumID *uint64
}

// Query 对齐 privilege_lite.rs 的 Query：resources 批量。
type Query struct {
	Resources []ResourceQuery
}

// Client 是 RequestEndpoint 的最小传输接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// requestResource 对齐 privilege_lite.rs 的 RequestResource（字段顺序即签名序）。
type requestResource struct {
	Type    string `json:"type"`
	PageID  uint32 `json:"page_id"`
	Hash    string `json:"hash"`
	AlbumID any    `json:"album_id"`
}

// requestBody 对齐 privilege_lite.rs 的 Body（字段顺序即签名序）。
type requestBody struct {
	Appid          uint32            `json:"appid"`
	AreaCode       uint32            `json:"area_code"`
	Behavior       string            `json:"behavior"`
	Clientver      uint32            `json:"clientver"`
	NeedHashOffset uint32            `json:"need_hash_offset"`
	Relate         uint32            `json:"relate"`
	SupportVerify  uint32            `json:"support_verify"`
	Resource       []requestResource `json:"resource"`
	Qualities      [9]string         `json:"qualities"`
}

// Execute 对齐 privilege_lite.rs 的 execute：校验 → 小写化 → 组装 body → 请求 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]domain.ResourcePrivileges, error) {
	if len(q.Resources) == 0 || len(q.Resources) > 100 {
		return nil, apierr.New(apierr.KindInput, "歌曲权益查询参数无效")
	}
	for _, r := range q.Resources {
		if !apivalidate.Hash32(r.Hash) {
			return nil, apierr.New(apierr.KindInput, "歌曲权益查询参数无效")
		}
	}
	seen := make(map[string]struct{}, len(q.Resources))
	for _, r := range q.Resources {
		seen[strings.ToLower(r.Hash)] = struct{}{}
	}
	if len(seen) != len(q.Resources) {
		return nil, apierr.New(apierr.KindInput, "重复的歌曲权益查询")
	}

	resource := make([]requestResource, 0, len(q.Resources))
	for _, r := range q.Resources {
		var albumID any = uint32(0)
		if r.AlbumID != nil {
			albumID = strconv.FormatUint(*r.AlbumID, 10)
		}
		resource = append(resource, requestResource{
			Type:    "audio",
			PageID:  0,
			Hash:    strings.ToLower(r.Hash),
			AlbumID: albumID,
		})
	}
	body, err := json.Marshal(requestBody{
		Appid:          3116,
		AreaCode:       1,
		Behavior:       "play",
		Clientver:      11440,
		NeedHashOffset: 1,
		Relate:         1,
		SupportVerify:  1,
		Resource:       resource,
		Qualities: [9]string{
			"128", "320", "flac", "high", "viper_atmos",
			"viper_tape", "viper_clear", "super", "multitrack",
		},
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v2/get_res_privilege/lite",
		Router: "media.store.kugou.com",
		Method: http.MethodPost,
		Body:   body,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
