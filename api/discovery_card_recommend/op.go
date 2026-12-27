package discovery_card_recommend

import (
	"context"

	"probe/api"
	"probe/api/discoverycards"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpDiscoveryCardRecommend, SnakeName: "discovery_card_recommend",
		Upstream: "module/discovery_card_recommend.rs", OriginHint: "gateway.kugou.com",
		NewQuery: func() any { return &discoverycards.Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*discoverycards.Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "discovery_card_recommend 查询类型不匹配")
			}
			ec, ok := c.(discoverycards.DiscoveryClient)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "推荐卡片需要 discovery 传输")
			}
			return discoverycards.Recommend(ctx, ec, id, *query)
		},
	})
}
