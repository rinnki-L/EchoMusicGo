// Package discovery_card_recommend 实现发现卡片推荐代理端点
// （上游 module/discovery_card_recommend.rs，协议在 util/discovery_cards.rs）。
package discovery_card_recommend

import (
	"context"
	"encoding/json"

	"probe/api"
	"probe/api/discoverycards"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpDiscoveryCardRecommend, SnakeName: "discovery_card_recommend",
		Upstream: "module/discovery_card_recommend.rs", OriginHint: "gateway/discovery-card-proxy",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "discovery_card_recommend 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "discovery_card_recommend 传输客户端不支持指定请求模式")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 util/discovery_cards.rs:28-45（三个端点共用同一 Query）。
type Query = discoverycards.Query

// Client 只声明本端点用到的传输模式（apiutil.Client 天然满足）。
type Client interface {
	RequestDiscovery(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// 运行期注册表传入的是 *apiutil.Client，必须满足本端点用到的传输模式。
var _ Client = (*apiutil.Client)(nil)

// Execute 对齐 discovery_card_recommend.rs:9-15 → discovery_cards.rs:303-410：
// 首轮 youth_recommend，full 时补 listen，直接返回代理原始 JSON（无 DTO）。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (json.RawMessage, error) {
	raw, err := discoverycards.Recommend(ctx, client, id, q)
	if err != nil {
		return nil, err
	}
	return Convert(raw), nil
}
