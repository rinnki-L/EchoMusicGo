package home_discover

import (
	"encoding/json"

	"probe/domain"
)

// DiscoverRecommendations 对齐 home_discover.rs:40-46。
type DiscoverRecommendations struct {
	Items         []DiscoverItem    `json:"items"`
	UnmappedItems []json.RawMessage `json:"unmapped_items"`
}

// DiscoverItem 对齐 home_discover.rs:47-54。
type DiscoverItem struct {
	ItemID    string               `json:"item_id"`
	AlgPath   string               `json:"alg_path"`
	StartTime *string              `json:"start_time"`
	Song      domain.DiscoverySong `json:"song"`
}
