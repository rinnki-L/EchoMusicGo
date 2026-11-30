package top_song

import "probe/domain"

// NewSongs 对齐 top_song.rs:193-197。
type NewSongs struct {
	Total *uint64   `json:"total"`
	Songs []NewSong `json:"songs"`
}

// NewSong 对齐 top_song.rs:198-203（#[serde(flatten)] song）。
type NewSong struct {
	domain.SongSummary
	Metadata Metadata `json:"metadata"`
}

// Metadata 对齐 top_song.rs:204-210（#[serde(flatten)] catalog）。
type Metadata struct {
	domain.SongMetadata
	Chart             Chart     `json:"chart"`
	DefaultAliasCodes []*uint32 `json:"default_alias_codes"`
}

// Chart 对齐 top_song.rs:211-219。
type Chart struct {
	RankID           string  `json:"rank_id"`
	Issue            string  `json:"issue"`
	RankCID          *uint64 `json:"rank_cid"`
	Position         *int64  `json:"position"`
	PreviousPosition *int64  `json:"previous_position"`
	Change           *int64  `json:"change"`
}
