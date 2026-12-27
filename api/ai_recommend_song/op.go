package ai_recommend_song

import (
	"context"
	"net/http"
	"time"

	"probe/api"
	"probe/api/aifree"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpAIRecommendSong, SnakeName: "ai_recommend_song",
		Upstream: "module/ai_recommend_song.rs", OriginHint: "gateway.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "ai_recommend_song 查询类型不匹配")
			}
			ec, ok := c.(DiscoveryClient)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "免费听推荐需要 discovery 传输")
			}
			return Execute(ctx, ec, id, *query)
		},
	})
}

// Query 对齐 ai_recommend_song.rs:567-582：数字分页（page/pagesize/source）。
// 缺省 page=1、pagesize=30、source=2。
type Query struct {
	Page     uint32
	PageSize uint32
	Source   uint32
}

// DiscoveryClient 只需 RequestDiscovery（apiutil.Client / api.ExtendedClient 均满足）。
type DiscoveryClient interface {
	RequestDiscovery(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Execute 对齐 ai_recommend_song.rs:595-611：走 util/ai_free_listen::send，
// POST /concepts/v1/ai/recommend_song，固定 appid/clientver 身份参数 + 对精确
// body 的 android 签名。
func Execute(ctx context.Context, client DiscoveryClient, id apiutil.Identity, q Query) (*FreeListenSongs, error) {
	page, pageSize, source := q.Page, q.PageSize, q.Source
	if page == 0 {
		page = 1
	}
	if pageSize == 0 {
		pageSize = 30
	}
	if source == 0 {
		source = 2
	}
	body := aifree.Body(id, page, pageSize, source)
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: "/concepts/v1/ai/recommend_song",
		Method: http.MethodPost,
		Params: aifree.Params(id, body, time.Now().Unix()),
		Body:   body,
		Headers: map[string]string{
			"User-Agent":   "Android16-1070-11621-130-0-AIRecommendSong",
			"Content-Type": "application/json; charset=utf-8",
		},
	}
	raw, err := client.RequestDiscovery(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
