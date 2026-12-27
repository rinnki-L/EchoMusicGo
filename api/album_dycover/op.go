// Package album_dycover 实现动态专辑封面端点（上游 module/album_dycover.rs）。
//
// 与其它端点不同：它走固定公开 artwork origin（kmrcdn.service.kugou.com/v2/album/audio），
// 不带账号/设备身份、不用 Android 签名。因此执行用 AlbumArtwork 专用传输，
// 而非通用 RequestEndpoint。URL 含签名，只进临时内存，绝不写日志/错误。
package album_dycover

import (
	"context"
	"encoding/json"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpAlbumDycover, SnakeName: "album_dycover",
		Upstream: "module/album_dycover.rs", OriginHint: "kmrcdn.service.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "album_dycover 查询类型不匹配")
			}
			ac, ok := c.(ArtworkClient)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "album_dycover 缺少 artwork 传输")
			}
			cover, err := Execute(ctx, ac, *query)
			if err != nil {
				return nil, err
			}
			return cover, nil
		},
	})
}

// Query 对齐 album_dycover.rs:7-13。
type Query struct {
	AlbumAudioID uint64
	AlbumID      uint64
}

// ArtworkClient 是固定公开 artwork 传输的最小接口（apiutil.Client 天然满足）。
type ArtworkClient interface {
	AlbumArtwork(ctx context.Context, params map[string]string) ([]byte, error)
}

// Execute 对齐 album_dycover.rs:106-124：装配 data 参数，取 artwork 后解码。
func Execute(ctx context.Context, client ArtworkClient, q Query) (*DynamicCover, error) {
	if q.AlbumAudioID == 0 && q.AlbumID == 0 {
		return nil, apierr.New(apierr.KindInput, "缺少专辑资源")
	}
	item := map[string]any{"album_audio_id": q.AlbumAudioID}
	if q.AlbumID > 0 {
		item["album_id"] = q.AlbumID
	}
	data, err := json.Marshal([]map[string]any{item})
	if err != nil {
		return nil, apierr.New(apierr.KindInternal, "无法编码请求体")
	}
	params := map[string]string{
		"appid":     "1005",
		"clientver": "20489",
		"data":      string(data),
		"isCdn":     "1",
		"query":     "audioPlay",
	}
	raw, err := client.AlbumArtwork(ctx, params)
	if err != nil {
		return nil, err
	}
	return Convert(raw, q.AlbumID)
}
