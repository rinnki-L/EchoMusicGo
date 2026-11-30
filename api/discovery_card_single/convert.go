package discovery_card_single

import "probe/api/discoverycards"

// Convert 对齐 discovery_cards.rs:178-271：单卡响应 → Card。纯函数。
func Convert(raw []byte, id uint32) (*discoverycards.Card, error) {
	return discoverycards.Convert(id, raw)
}
