package services

// 概念推荐卡编排（util/discovery_cards.rs）：单卡直连 / 批量代理 / 标签预览。
//
// 传输走 request_discovery（预签名参数原样发送）。services 只做身份注入与
// 回包归一，签名/解码契约在 api/discoverycards。依赖方向：services → api。

import (
	"context"
	"fmt"

	"probe/api/discoverycards"
	"probe/store"
)

// DiscoveryCardService 是概念推荐卡编排入口。
type DiscoveryCardService struct {
	st     *store.Store
	client discoveryCaller
}

func NewDiscoveryCard(st *store.Store, client discoveryCaller) *DiscoveryCardService {
	return &DiscoveryCardService{st: st, client: client}
}

func (s *DiscoveryCardService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Single 单卡直连（discovery_card_single，可按 q.CardID 指定卡）。
func (s *DiscoveryCardService) Single(ctx context.Context, q discoverycards.Query) (*discoverycards.Card, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return discoverycards.Single(ctx, s.client, id, q, nil)
}

// Tag 标签预览（discovery_card_tag，固定卡 3103，detail=false）。
func (s *DiscoveryCardService) Tag(ctx context.Context, q discoverycards.Query) (*discoverycards.Card, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	fixed := uint32(3103)
	return discoverycards.Single(ctx, s.client, id, q, &fixed)
}

// Recommend 多卡批处理代理（discovery_card_recommend）。
func (s *DiscoveryCardService) Recommend(ctx context.Context, q discoverycards.Query) (*discoverycards.RecommendResult, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return discoverycards.Recommend(ctx, s.client, id, q)
}

// RecommendCards 拉一批概念推荐卡并逐个解码成 Card。
// 子响应里业务失败/解码失败的卡被跳过（不连坐其它卡），原样错误仍可从
// Recommend 取得。Parse 固定 false，以便逐个子 body 交给 Convert 解码。
func (s *DiscoveryCardService) RecommendCards(ctx context.Context, q discoverycards.Query) ([]*discoverycards.Card, error) {
	q.Parse = false
	res, err := s.Recommend(ctx, q)
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, nil
	}
	out := make([]*discoverycards.Card, 0, len(res.Responses))
	for _, item := range res.Responses {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		module, _ := m["module"].(string)
		cardID, ok := discoverycards.ModuleID(module)
		if !ok {
			continue
		}
		body, ok := m["body"].(string)
		if !ok || body == "" {
			continue
		}
		card, err := discoverycards.Convert(cardID, []byte(body))
		if err != nil {
			continue
		}
		out = append(out, card)
	}
	return out, nil
}
