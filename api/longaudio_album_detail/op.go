// Package longaudio_album_detail 批量解析专辑的内容分类（上游 module/longaudio_album_detail.rs），
// 收藏专辑列表本身不带分类，据此判定有声书等类别。
package longaudio_album_detail

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpLongaudioAlbumDetail, SnakeName: "longaudio_album_detail",
		Upstream: "module/longaudio_album_detail.rs", OriginHint: "gateway.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "longaudio_album_detail 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct{ IDs []uint64 }

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

type wire struct {
	Status    uint32      `json:"status"`
	ErrorCode int64       `json:"error_code"`
	Data      []wireAlbum `json:"data"`
}

type wireAlbum struct {
	AlbumID  *uint64 `json:"album_id"`
	Category *uint32 `json:"category"`
}

// Execute 对齐 longaudio_album_detail.rs:24-64：POST /openapi/v2/broadcast，
// KG-TID:78，返回 album_id → category 映射（只保留两者都有的条目）。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (map[string]uint32, error) {
	if len(q.IDs) == 0 || len(q.IDs) > 50 {
		return nil, apierr.New(apierr.KindInput, "专辑编号无效")
	}
	data := make([]map[string]string, 0, len(q.IDs))
	for _, albumID := range q.IDs {
		if albumID == 0 {
			return nil, apierr.New(apierr.KindInput, "专辑编号无效")
		}
		data = append(data, map[string]string{"album_id": strconv.FormatUint(albumID, 10)})
	}
	body, _ := json.Marshal(map[string]any{
		"data":           data,
		"show_album_tag": 1,
		"fields":         "album_name,album_id,category,authors,sizable_cover,intro,author_name,trans_param,album_tag,mix_intro,full_intro,is_publish",
	})
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: "/openapi/v2/broadcast",
		Method: http.MethodPost, Body: body,
		Headers: map[string]string{"KG-TID": "78"},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}

// Convert 是纯函数：原始响应 → album_id → category。对齐 longaudio_album_detail.rs:5-64。
func Convert(raw []byte) (map[string]uint32, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	out := make(map[string]uint32, len(w.Data))
	for _, a := range w.Data {
		if a.AlbumID == nil || a.Category == nil {
			continue
		}
		out[strconv.FormatUint(*a.AlbumID, 10)] = *a.Category
	}
	return out, nil
}
