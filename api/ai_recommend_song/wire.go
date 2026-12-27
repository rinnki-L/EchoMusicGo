package ai_recommend_song

import (
	"encoding/json"

	"probe/domain"
)

// wire 对齐 module/ai_recommend_song.rs:16-24。
type wire struct {
	Status  uint32          `json:"status"`
	Errcode int64           `json:"errcode"`
	Data    json.RawMessage `json:"data"`
}

// wireData 对齐 module/ai_recommend_song.rs:25-31。
type wireData struct {
	CardInfo *CardInfo         `json:"card_info"`
	List     []json.RawMessage `json:"list"`
}

// CardInfo 对齐 module/ai_recommend_song.rs:32-38。
type CardInfo struct {
	CardTitle string  `json:"card_title"`
	CardID    *uint64 `json:"card_id"`
}

// FreeListenSongs 对齐 module/ai_recommend_song.rs:227-231。
type FreeListenSongs struct {
	Songs    []domain.DiscoverySong `json:"songs"`
	CardInfo *CardInfo              `json:"card_info"`
}
