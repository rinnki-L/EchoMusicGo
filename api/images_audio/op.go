// Package images_audio 实现歌曲关联的歌手图片端点（上游 module/images_audio.rs）。
//
// GET /v2/author_image/audio 走独立 CDN origin（expendablekmr.kugou.com），并按
// request_audio_images 的 clear_defaults 语义签名：URL 不注入账号/设备默认参数，
// 仅对端点参数做 Android 参数签名（request.rs:412-419）。resources 以声明序序列化
// 进 data 参数（签名覆盖该 JSON），所以字段顺序与 id_or_zero 编码必须逐字对齐。
package images_audio

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"probe/api"
	"probe/api/apivalidate"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpImagesAudio,
		SnakeName:  "images_audio",
		Upstream:   "module/images_audio.rs",
		OriginHint: "artist_images (expendablekmr.kugou.com) /v2/author_image/audio",
		NewQuery:   func() any { return &Query{Count: 5} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "images_audio 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "images_audio 缺少清空默认值传输能力")
			}
			result, err := Execute(ctx, client, id, *query)
			if err != nil {
				return nil, err
			}
			return result, nil
		},
	})
}

// ResourceID 对齐 images_audio.rs 的 id_or_zero：0 序列化为数字 0，非 0 序列化为
// 十进制字符串（签名覆盖序列化字节，必须一致）。
type ResourceID uint64

func (v ResourceID) MarshalJSON() ([]byte, error) {
	if v == 0 {
		return []byte("0"), nil
	}
	return []byte(strconv.Quote(strconv.FormatUint(uint64(v), 10))), nil
}

// Resource 对齐 images_audio.rs:9-20（Serialize 字段顺序即签名序）。
type Resource struct {
	AudioID      ResourceID `json:"audio_id"`
	Hash         string     `json:"hash"`
	AlbumAudioID ResourceID `json:"album_audio_id"`
	Filename     string     `json:"filename"`
}

// Query 对齐 images_audio.rs:30-36：resources + count（默认 5）。
type Query struct {
	Resources []Resource
	Count     uint32
}

// Client 需要 request_audio_images 的清空默认值传输（apiutil.Client 天然满足）。
type Client interface {
	RequestClearDefaults(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 images_audio.rs 的 execute：参数校验 → 请求 → Convert。
// count 的默认值 5 只属于「请求缺字段」语义，由注册表 NewQuery 提供；显式
// count=0 与上游一致按 1..=50 校验拒绝，不能在这里改写成 5。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([][]ArtistImages, error) {
	params, err := parameters(q)
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginArtistImages,
		Path:   "/v2/author_image/audio",
		Method: http.MethodGet,
		Params: params,
	}
	raw, err := client.RequestClearDefaults(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}

// parameters 对齐 images_audio.rs 的 parameters：校验 resources/count/hash/filename，
// 组装固定参数与 data（resources 的 JSON，保序）。
func parameters(q Query) (map[string]string, error) {
	if len(q.Resources) == 0 || len(q.Resources) > 100 || q.Count < 1 || q.Count > 50 {
		return nil, apierr.New(apierr.KindInput, "歌曲图片查询参数无效")
	}
	for _, r := range q.Resources {
		if !apivalidate.Hash32(r.Hash) || len(r.Filename) > 16384 {
			return nil, apierr.New(apierr.KindInput, "歌曲图片查询参数无效")
		}
	}
	data, err := json.Marshal(q.Resources)
	if err != nil {
		return nil, apierr.Encoding()
	}
	return map[string]string{
		"appid":        "3116",
		"clientver":    "11440",
		"count":        strconv.FormatUint(uint64(q.Count), 10),
		"data":         string(data),
		"isCdn":        "1",
		"publish_time": "1",
		"show_authors": "1",
	}, nil
}
