package ai_free_scene_recommend

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpAIFreeSceneRecommend, SnakeName: "ai_free_scene_recommend",
		Upstream: "module/ai_free_scene_recommend.rs", OriginHint: "gateway.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "ai_free_scene_recommend 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct {
	TagID      uint32
	FilterList []string
}

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 ai_free_scene_recommend.rs:87-107：POST
// /concepts/v1/scene/concept_scene_song，平台参数 clientver=11621，召回类型 song、
// pagesize=30，标准请求（注入身份默认参数）。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Songs, error) {
	if q.TagID == 0 {
		return nil, apierr.New(apierr.KindInput, "场景标签不能为空")
	}
	filterList := q.FilterList
	if filterList == nil {
		filterList = []string{}
	}
	body, _ := json.Marshal(map[string]any{
		"recall_type": "song", "pagesize": 30, "filter_list": filterList,
	})
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: "/concepts/v1/scene/concept_scene_song",
		Method: http.MethodPost, Body: body,
		Params: map[string]string{"tagid": strconv.FormatUint(uint64(q.TagID), 10), "clientver": "11621"},
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
