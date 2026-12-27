package discovery_card_tag

import (
	"context"

	"probe/api"
	"probe/api/discoverycards"
	"probe/apierr"
	"probe/apiutil"
)

// fixedTagCardID 对齐 module/discovery_card_tag.rs：tag 路由固定卡 3103。
const fixedTagCardID uint32 = 3103

func init() {
	api.Register(api.Entry{
		Op: api.OpDiscoveryCardTag, SnakeName: "discovery_card_tag",
		Upstream: "module/discovery_card_tag.rs", OriginHint: "gateway.kugou.com",
		NewQuery: func() any { return &discoverycards.Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*discoverycards.Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "discovery_card_tag 查询类型不匹配")
			}
			ec, ok := c.(discoverycards.DiscoveryClient)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "推荐卡片需要 discovery 传输")
			}
			fixed := fixedTagCardID
			return discoverycards.Single(ctx, ec, id, *query, &fixed)
		},
	})
}
