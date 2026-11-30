// Package user_cloud_del 对应上游 crates/echo-api/src/module/user_cloud_del.rs：
// 通过 /v1/del_files 删除云盘文件。fileids 是 kv_id 删除身份，album_audio_id
// 缺省为 0；响应走加密体，解密失败时若仍是合法 JSON 则按明文协议错误体处理
// （user_cloud_del.rs:1-3, 100-110）。
package user_cloud_del

import (
	"context"
	"net/http"

	"probe/api"
	"probe/api/cloudlist"
	"probe/api/user_cloud"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserCloudDel,
		SnakeName:  "user_cloud_del",
		Upstream:   "module/user_cloud_del.rs",
		OriginHint: "mcloudservice.kugou.com /v1/del_files",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_cloud_del 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_cloud_del 缺少模式化传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// FileTarget 对齐 user_cloud_del.rs:20-26。
type FileTarget struct {
	KVid         uint64
	AlbumAudioID *uint64
}

// Query 对齐 user_cloud_del.rs:14-18。
type Query struct {
	Files []FileTarget
}

// Client 实现 request_mcloud。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// 测试缝。
var (
	newEnvelope = apiutil.NewPlaylistEnvelope
	nowSeconds  = func() uint64 { return cloudlist.NowSeconds() }
)

// Execute 对齐 user_cloud_del.rs:56-112。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*CloudDeleteResult, error) {
	if apiErr := cloudlist.Account(id); apiErr != nil {
		return nil, apiErr
	}
	if len(q.Files) == 0 || len(q.Files) > 200 {
		return nil, apierr.New(apierr.KindInput, "云盘删除条目无效")
	}
	targets := make([]map[string]any, 0, len(q.Files))
	for _, file := range q.Files {
		if apiErr := cloudlist.ValidID(file.KVid); apiErr != nil {
			return nil, apiErr
		}
		var albumAudioID uint64
		if file.AlbumAudioID != nil {
			albumAudioID = *file.AlbumAudioID
		}
		targets = append(targets, map[string]any{
			"kv_id":          file.KVid,
			"album_audio_id": albumAudioID,
		})
	}

	envelope, err := newEnvelope(map[string]any{"data": targets}, id.UserID, id.Token)
	if err != nil {
		return nil, asAPIError(err)
	}
	ep := apiutil.Endpoint{
		Origin:  apiutil.OriginMcloud,
		Path:    "/v1/del_files",
		Method:  http.MethodPost,
		Params:  user_cloud.TransportParams(id, nowSeconds(), upperASCII(envelope.Portrait)),
		Body:    envelope.Body,
		Headers: delHeaders(),
	}
	raw, rerr := client.RequestEndpointMode(ctx, id, ep, user_cloud.McloudMode)
	if rerr != nil {
		return nil, asAPIError(rerr)
	}
	plain, apiErr := user_cloud.DecryptOrPlain(envelope, raw)
	if apiErr != nil {
		return nil, apiErr
	}
	result, apiErr := convert(plain)
	if apiErr != nil {
		return nil, apiErr
	}
	return result, nil
}

func delHeaders() map[string]string {
	return map[string]string{
		"Content-Type": "application/json;charset=utf-8",
		"kg-rc":        "1",
		"kg-thash":     "5d816a0",
		"kg-rec":       "1",
		"kg-rf":        "B9EDA08A64250DEFFBCADDEE00F8F25F",
	}
}

func upperASCII(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'a' && b[i] <= 'z' {
			b[i] -= 'a' - 'A'
		}
	}
	return string(b)
}

func asAPIError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
