package discovery_card_tag

import "probe/api/discoverycards"

// Convert 对齐 discovery_cards.rs:178-271：3103 特化（groups 按标签分组）。
func Convert(raw []byte) (*discoverycards.Card, error) {
	return discoverycards.Convert(fixedCardID, raw)
}
