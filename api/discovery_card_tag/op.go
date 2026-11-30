// Package discovery_card_tag 实现发现卡片标签端点
// （上游 module/discovery_card_tag.rs，协议在 util/discovery_cards.rs）。
package discovery_card_tag

import (
	"context"

	"probe/api"
	"probe/api/discoverycards"
	"probe/apierr"
	"probe/apiutil"
)

const fixedCardID uint32 = 3103

func init() {
	api.Register(api.Entry{
		Op: api.OpDiscoveryCardTag, SnakeName: "discovery_card_tag",
		Upstream: "module/discovery_card_tag.rs", OriginHint: "gateway/discovery-card",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "discovery_card_tag 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "discovery_card_tag 传输客户端不支持指定请求模式")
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

// Execute 对齐 discovery_card_tag.rs:9-15 → discovery_cards.rs:272-302：
// card_id 固定 3103、detail 强制 false（标签卡形态），groups 按标签分组。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Card, error) {
	raw, err := discoverycards.FetchSingle(ctx, client, id, q, uint32Ptr(fixedCardID))
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}

func uint32Ptr(value uint32) *uint32 { return &value }
