// Package user_cloud_match 对应上游 crates/echo-api/src/module/user_cloud_match.rs：
// 上传指纹匹配（/v2/album_audio/audio）。已知 hash 返回嵌套分组；未知 hash
// 返回单个空对象（user_cloud_match.rs:1-3）。
package user_cloud_match

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"probe/api"
	"probe/api/cloudlist"
	"probe/api/user_cloud"
	"probe/api/user_cloud_upload"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserCloudMatch,
		SnakeName:  "user_cloud_match",
		Upstream:   "module/user_cloud_match.rs",
		OriginHint: "gateway.kugou.com /v2/album_audio/audio (x-router kmr.service.kugou.com)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_cloud_match 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_cloud_match 缺少模式化传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 user_cloud_match.rs:13-17。
type Query struct {
	Hash string
}

// Client 需要 request_mcloud。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

var nowSeconds = func() uint64 { return cloudlist.NowSeconds() }

// Execute 对齐 user_cloud_match.rs:73-107。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Matches, error) {
	if apiErr := cloudlist.Account(id); apiErr != nil {
		return nil, apiErr
	}
	if apiErr := user_cloud_upload.ValidateHash(q.Hash); apiErr != nil {
		return nil, apiErr
	}
	time := nowSeconds()
	body, err := json.Marshal(map[string]any{
		"appid":                     3116,
		"clienttime":                time,
		"clientver":                 11440,
		"data":                      []any{map[string]any{"hash": strings.ToLower(q.Hash)}},
		"dfid":                      id.DFID,
		"key":                       cloudlist.KeyedTime(time),
		"mid":                       id.MID,
		"show_privilege":            0,
		"show_author_alias":         0,
		"show_rel_album_audio_info": 0,
		"show_remarks":              0,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v2/album_audio/audio",
		Router: "kmr.service.kugou.com",
		Method: http.MethodPost,
		Params: map[string]string{},
		Body:   body,
		Headers: map[string]string{
			"Content-Type": "application/json;charset=utf-8",
			"clienttime":   strconv.FormatUint(time, 10),
			"kg-rc":        "1",
			"kg-thash":     "5d816a0",
			"kg-rec":       "1",
			"kg-rf":        "B9EDA08A64250DEFFBCADDEE00F8F25F",
		},
	}
	raw, rerr := client.RequestEndpointMode(ctx, id, ep, user_cloud.McloudMode)
	if rerr != nil {
		return nil, asAPIError(rerr)
	}
	result, apiErr := convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return result, nil
}

func asAPIError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
