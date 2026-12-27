// Package user_cloud_match 对应上游 module/user_cloud_match.rs：按文件指纹
// 查询云盘已有歌曲（mcloud 风格 POST `/v2/album_audio/audio`）。
//
// 契约：已知 hash 返回嵌套 groups（本包展开为 matches）；未知 hash 返回单个
// 空对象（保留在 extensions）；error_code 20017 为认证失败。请求体身份与
// 时间键复用 cloudlist，指纹校验复用 user_cloud_upload.ValidateHash。
package user_cloud_match

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"probe/api"
	"probe/api/cloudlist"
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

// Query 对齐 user_cloud_match.rs:10-12：只接受 hash。
type Query struct {
	Hash string
}

// Client 需要模式化传输以实现 request_mcloud（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// requestMode 对齐 request_mcloud（request.rs:458-467）：清空默认参数，
// 不注入 Android 签名；身份与时间键在请求体里。
var requestMode = apiutil.RequestMode{Cloud: true, ClearDefaults: true}

// 测试缝：秒级时钟。
var nowSeconds = cloudlist.NowSeconds

// Execute 对齐 user_cloud_match.rs:70-111：账号/指纹校验 → 固定 body POST → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Matches, error) {
	if apiErr := cloudlist.Account(id); apiErr != nil {
		return nil, apiErr
	}
	if apiErr := user_cloud_upload.ValidateHash(q.Hash); apiErr != nil {
		return nil, apiErr
	}
	now := nowSeconds()
	body, err := json.Marshal(map[string]any{
		"appid":                     3116,
		"clienttime":                now,
		"clientver":                 11440,
		"data":                      []any{map[string]any{"hash": strings.ToLower(q.Hash)}},
		"dfid":                      id.DFID,
		"key":                       cloudlist.KeyedTime(now),
		"mid":                       id.MID,
		"show_privilege":            0,
		"show_author_alias":         0,
		"show_rel_album_audio_info": 0,
		"show_remarks":              0,
	})
	if err != nil {
		return nil, apierr.New(apierr.KindInternal, "云盘匹配请求编码失败")
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v2/album_audio/audio",
		Router: "kmr.service.kugou.com",
		Method: http.MethodPost,
		Body:   body,
		Headers: map[string]string{
			"Content-Type": "application/json;charset=utf-8",
			"clienttime":   strconv.FormatUint(now, 10),
			"kg-rc":        "1",
			"kg-thash":     "5d816a0",
			"kg-rec":       "1",
			"kg-rf":        "B9EDA08A64250DEFFBCADDEE00F8F25F",
		},
	}
	raw, rerr := client.RequestEndpointMode(ctx, id, ep, requestMode)
	if rerr != nil {
		return nil, apierr.Coerce(rerr)
	}
	matches, apiErr := Convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return matches, nil
}
