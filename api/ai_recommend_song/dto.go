package ai_recommend_song

import "probe/domain"

// FreeListenSongs 对齐 ai_recommend_song.rs:228-232。
type FreeListenSongs struct {
	Songs    []domain.DiscoverySong `json:"songs"`
	CardInfo *CardInfo              `json:"card_info"`
}
