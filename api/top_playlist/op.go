// Package top_playlist 实现推荐歌单端点（上游 module/top_playlist.rs）。
package top_playlist

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"probe/api"
	"probe/api/apivalidate"
	"probe/api/playlistcard"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpTopPlaylist, SnakeName: "top_playlist",
		Upstream: "module/top_playlist.rs", OriginHint: "specialrec.service.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "top_playlist 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct{ CategoryID string }

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 top_playlist.rs:153-167：校验 category_id 十进制，POST /v2/special_recommend。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) ([]playlistcard.PlaylistCard, error) {
	if !apivalidate.DecimalID(q.CategoryID) {
		return nil, apierr.New(apierr.KindInput, "推荐歌单分类无效")
	}
	now := strconv.FormatInt(time.Now().Unix(), 10)
	body, _ := json.Marshal(map[string]any{
		"appid": 3116, "mid": id.MID, "clientver": 11440, "platform": "android",
		"clienttime": now, "userid": id.UserID, "module_id": 1, "page": 1, "pagesize": 30,
		"key": apiutil.TimestampKey(uint64(time.Now().UnixMilli())),
		"special_recommend": map[string]any{
			"withtag": "1", "withsong": "0", "sort": 1, "ugc": 1,
			"is_selected": 0, "withrecommend": 1, "area_code": 1, "categoryid": q.CategoryID,
		},
		"req_multi": 1, "retrun_min": 5, "return_special_falg": 1,
	})
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: "/v2/special_recommend",
		Router: "specialrec.service.kugou.com", Method: http.MethodPost, Body: body,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
