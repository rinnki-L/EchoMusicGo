// Package ktv_bg_video 实现 KTV 皮肤的可选静音背景视频端点（上游
// module/ktv_bg_video.rs）。只有 tracker 能授予 URL；MV 元数据、音频资源与
// hash 绝不作备选播放地址。需登录态（identity 进请求体）。
package ktv_bg_video

import (
	"context"
	"encoding/json"
	"net/http"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpKtvBgVideo, SnakeName: "ktv_bg_video",
		Upstream: "module/ktv_bg_video.rs", OriginHint: "gateway",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "ktv_bg_video 查询类型不匹配")
			}
			tracks, err := Execute(ctx, c, id, *query)
			if err != nil {
				return nil, err
			}
			return tracks, nil
		},
	})
}

// Query 对齐 ktv_bg_video.rs:11-20。Quality 默认 2。
type Query struct {
	IDs     []uint64
	Quality uint32
	VideoID uint64
}

// Execute 对齐 ktv_bg_video.rs:75-99：POST /openapi/v1/batch/audio_mv_play，
// 请求体带 userid/token 与 data 数组；须登录。
func Execute(ctx context.Context, client api.Client, id apiutil.Identity, q Query) ([]KtvVideo, error) {
	if len(q.IDs) == 0 || containsZero(q.IDs) || id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindInput, "请登录后选择歌曲")
	}
	quality := q.Quality
	if quality == 0 {
		quality = 2
	}
	items := make([]map[string]any, 0, len(q.IDs))
	for _, sid := range q.IDs {
		items = append(items, map[string]any{
			"album_audio_id": sid, "quality": quality, "video_id": q.VideoID,
		})
	}
	body, err := json.Marshal(map[string]any{"userid": id.UserID, "token": id.Token, "data": items})
	if err != nil {
		return nil, apierr.New(apierr.KindInternal, "无法编码请求体")
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: "/openapi/v1/batch/audio_mv_play",
		Method: http.MethodPost, Body: body,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}

func containsZero(ids []uint64) bool {
	for _, v := range ids {
		if v == 0 {
			return true
		}
	}
	return false
}
