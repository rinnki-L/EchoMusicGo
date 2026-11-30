package rank_audio

import "probe/domain"

// RankSongs 对齐 rank_audio.rs:203-207。
type RankSongs struct {
	Total *uint64                `json:"total"`
	Songs []domain.DiscoverySong `json:"songs"`
}
