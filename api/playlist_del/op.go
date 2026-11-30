// Package playlist_del 对应上游 crates/echo-api/src/module/playlist_del.rs：
// 云歌单删除。即使新建的是 type=0，删除一律用 type=1（playlist_del.rs:1）。
package playlist_del

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"probe/api"
	"probe/api/cloudlist"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpPlaylistDel,
		SnakeName:  "playlist_del",
		Upstream:   "module/playlist_del.rs",
		OriginHint: "cloudlist.service.kugou.com /v2/delete_list",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "playlist_del 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 playlist_del.rs:13-17。
type Query struct {
	CloudListID uint64
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// 测试缝：上游用真随机的 PlaylistEnvelope::new 与系统时钟；
// 用例固定 seed/时间以断言 body 可解密回原 JSON、params 可复算。
var (
	newEnvelope = apiutil.NewPlaylistEnvelope
	nowSeconds  = cloudlist.NowSeconds
)

// buildBody 对齐 playlist_del.rs:65-69。
func buildBody(q Query) map[string]any {
	return map[string]any{
		"listid":    q.CloudListID,
		"total_ver": 0,
		"type":      1,
	}
}

// buildParams 对齐 playlist_del.rs:77-83：信封参数 + 写请求时间戳，p 大写。
func buildParams(envelope *apiutil.PlaylistEnvelope, time uint64) map[string]string {
	return map[string]string{
		"clienttime": strconv.FormatUint(time, 10),
		"key":        cloudlist.KeyedTime(time),
		"last_area":  "gztx",
		"last_time":  strconv.FormatUint(time, 10),
		// 上游 portrait.to_uppercase()（playlist_del.rs:82）。
		"p": strings.ToUpper(envelope.Portrait),
	}
}

// Execute 对齐 playlist_del.rs:58-89：账号/ID 校验 → 信封 → 普通请求
// （非云传输，仍带 Android 签名）→ 解密 → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.LibraryPlaylistChange, error) {
	if apiErr := cloudlist.Account(id); apiErr != nil {
		return nil, apiErr
	}
	if apiErr := cloudlist.ValidID(q.CloudListID); apiErr != nil {
		return nil, apiErr
	}
	// 信封入参是 JSON 值而非已编码字节（playlist_del.rs:65-69）：
	// 直接把 []byte 交给 jsonBytes 会被 base64 成字符串。
	envelope, err := newEnvelope(buildBody(q), id.UserID, id.Token)
	if err != nil {
		return nil, asApiError(err)
	}
	time := nowSeconds()
	raw, err := client.RequestEndpoint(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v2/delete_list",
		Router: "cloudlist.service.kugou.com",
		Method: http.MethodPost,
		Params: buildParams(envelope, time),
		// 普通请求走 base64 密文体（playlist_del.rs:84）。
		Body: envelope.Base64Body(),
	})
	if err != nil {
		return nil, asApiError(err)
	}
	plain, err := envelope.Decrypt(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	change, apiErr := Convert(plain, q.CloudListID)
	if apiErr != nil {
		return nil, apiErr
	}
	return change, nil
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
