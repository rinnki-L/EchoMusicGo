// Package album_dycover 实现动态专辑封面端点（上游 module/album_dycover.rs）。
package album_dycover

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpAlbumDycover, SnakeName: "album_dycover",
		Upstream: "module/album_dycover.rs", OriginHint: "album_cover",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "album_dycover 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "album_dycover 传输客户端不支持指定请求模式")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 album_dycover.rs:9-13：album_audio_id 必填语义由执行期校验，
// album_id 缺省 0。
type Query struct {
	AlbumAudioID uint64
	AlbumID      uint64
}

// Client 只声明本端点用到的传输模式（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// 运行期注册表传入的是 *apiutil.Client，必须满足本端点用到的传输模式。
var _ Client = (*apiutil.Client)(nil)

// coverItem 对齐 request.rs:725-728 的 data 元素；album_id 仅在 >0 时出现。
// 字段顺序即序列化顺序（签名覆盖 data 原文）。
type coverItem struct {
	AlbumAudioID uint64 `json:"album_audio_id"`
	AlbumID      uint64 `json:"album_id,omitempty"`
}

// buildParams 是纯函数：对齐 request.rs:729-738，签名在加入 signature 之前计算。
func buildParams(q Query) (map[string]string, error) {
	data, err := json.Marshal([]coverItem{{AlbumAudioID: q.AlbumAudioID, AlbumID: q.AlbumID}})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return map[string]string{
		"appid":     "1005",
		"clientver": "20489",
		"data":      string(data),
		"isCdn":     "1",
		"query":     "audioPlay",
	}, nil
}

// Execute 对齐 album_dycover.rs:87-95 + request.rs:724-749：
// Origin=AlbumCover、GET /v2/album/audio、cloud+clear_defaults（无账号/无 kg 默认）、
// 端点级 dfid/mid/clienttime 头覆盖默认身份头。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*DynamicCover, error) {
	if q.AlbumAudioID == 0 && q.AlbumID == 0 {
		return nil, apierr.New(apierr.KindInput, "缺少专辑资源")
	}
	params, err := buildParams(q)
	if err != nil {
		return nil, err
	}
	params["signature"] = apiutil.AlbumCoverSignature(params)

	ep := apiutil.Endpoint{
		Origin: apiutil.OriginAlbumCover,
		Path:   "/v2/album/audio",
		Method: http.MethodGet,
		Params: params,
		Headers: map[string]string{
			"dfid":       "-",
			"mid":        "undefined",
			"clienttime": strconv.FormatInt(time.Now().Unix(), 10),
		},
	}
	raw, reqErr := client.RequestEndpointMode(ctx, id, ep, apiutil.ModeDiscovery)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw, q.AlbumID)
}
