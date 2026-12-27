package discovery_card_single

import (
	"context"

	"probe/api"
	"probe/api/discoverycards"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpDiscoveryCardSingle, SnakeName: "discovery_card_single",
		Upstream: "module/discovery_card_single.rs", OriginHint: "gateway.kugou.com",
		NewQuery: func() any { return &discoverycards.Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*discoverycards.Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "discovery_card_single 查询类型不匹配")
			}
			ec, ok := c.(discoverycards.DiscoveryClient)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "推荐卡片需要 discovery 传输")
			}
			return discoverycards.Single(ctx, ec, id, *query, nil)
		},
	})
}
