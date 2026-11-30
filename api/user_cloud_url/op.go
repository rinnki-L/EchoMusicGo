// Package user_cloud_url 对应上游 crates/echo-api/src/module/user_cloud_url.rs：
// 取云盘文件的播放地址（/bsstrackercdngz/v2/query_musicclound_url，GET）。
// 这是普通签名请求（Gateway + Android 签名），不是 mcloud 信封（user_cloud_url.rs:113-122）。
package user_cloud_url

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"probe/api"
	"probe/api/apivalidate"
	"probe/api/cloudlist"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserCloudURL,
		SnakeName:  "user_cloud_url",
		Upstream:   "module/user_cloud_url.rs",
		OriginHint: "gateway.kugou.com /bsstrackercdngz/v2/query_musicclound_url",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_cloud_url 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 user_cloud_url.rs:11-21（hash 必填，其余有 default）。
type Query struct {
	Hash         string
	AlbumAudioID uint64
	AudioID      uint64
	Name         string
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 user_cloud_url.rs:89-124：账号/hash 校验 → GET 取址 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*CloudSource, error) {
	if apiErr := cloudlist.Account(id); apiErr != nil {
		return nil, apiErr
	}
	if !apivalidate.Hash32(q.Hash) {
		return nil, apierr.New(apierr.KindInput, "云盘歌曲hash无效")
	}
	hash := strings.ToLower(q.Hash)
	params := map[string]string{
		"hash":           hash,
		"ssa_flag":       "is_fromtrack",
		"version":        "20102",
		"ssl":            "0",
		"album_audio_id": strconv.FormatUint(q.AlbumAudioID, 10),
		"pid":            "20026",
		"audio_id":       strconv.FormatUint(q.AudioID, 10),
		"kv_id":          "2",
		"key":            apiutil.CloudKey(hash),
		"bucket":         "musicclound",
		"name":           q.Name,
		"with_res_tag":   "0",
	}
	raw, err := client.RequestEndpoint(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/bsstrackercdngz/v2/query_musicclound_url",
		Method: http.MethodGet,
		Params: params,
	})
	if err != nil {
		return nil, asAPIError(err)
	}
	source, apiErr := convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return source, nil
}

func asAPIError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
