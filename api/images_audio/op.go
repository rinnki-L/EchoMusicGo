// Package images_audio 实现歌曲关联的歌手图片端点（上游 module/images_audio.rs）。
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
		Op: api.OpImagesAudio, SnakeName: "images_audio",
		Upstream: "module/images_audio.rs", OriginHint: "artist_images",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "images_audio 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "images_audio 传输客户端不支持指定请求模式")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Resource 对齐 images_audio.rs:11-23。provider 对这段 JSON 原文签名：
// 非零 ID 序列化成十进制字符串，0 序列化成数字 0，字段顺序按声明顺序。
type Resource struct {
	AudioID      uint64
	Hash         string
	AlbumAudioID uint64
	Filename     string
}

// MarshalJSON 对齐 images_audio.rs:24-30 id_or_zero。
func (r Resource) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		AudioID      any    `json:"audio_id"`
		Hash         string `json:"hash"`
		AlbumAudioID any    `json:"album_audio_id"`
		Filename     string `json:"filename"`
	}{
		AudioID:      idOrZero(r.AudioID),
		Hash:         r.Hash,
		AlbumAudioID: idOrZero(r.AlbumAudioID),
		Filename:     r.Filename,
	})
}

func idOrZero(value uint64) any {
	if value == 0 {
		return uint64(0)
	}
	return strconv.FormatUint(value, 10)
}

// Query 对齐 images_audio.rs:32-40：count 缺省 5（serde default），执行期归一。
type Query struct {
	Resources []Resource
	Count     uint32
}

const (
	defaultImageCount uint32 = 5
	maxResources      uint32 = 100
	maxFilenameBytes         = 16384
)

// Client 只声明本端点用到的传输模式（apiutil.Client 天然满足）。
type Client interface {
	RequestClearDefaults(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// 运行期注册表传入的是 *apiutil.Client，必须满足本端点用到的传输模式。
var _ Client = (*apiutil.Client)(nil)

// parameters 是纯函数：对齐 images_audio.rs:159-182 的校验与参数装配。
func parameters(q Query) (map[string]string, error) {
	if len(q.Resources) == 0 || len(q.Resources) > int(maxResources) ||
		q.Count < 1 || q.Count > 50 {
		return nil, apierr.New(apierr.KindInput, "歌曲图片查询参数无效")
	}
	for _, resource := range q.Resources {
		if !apivalidate.Hash32(resource.Hash) || len(resource.Filename) > maxFilenameBytes {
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

// Execute 对齐 images_audio.rs:183-203：Origin=ArtistImages、GET
// /v2/author_image/audio、clear_defaults（保留 Android 参数签名）。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([][]ArtistImages, error) {
	if q.Count == 0 {
		q.Count = defaultImageCount
	}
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
	raw, reqErr := client.RequestClearDefaults(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw)
}
