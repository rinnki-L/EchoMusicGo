package album_songs

import "probe/domain"

// AlbumTrack 对齐 album_songs.rs:158-166。
type AlbumTrack struct {
	Song              domain.SongSummary      `json:"song"`
	Metadata          domain.CatalogSongFacts `json:"metadata"`
	Disc              *uint32                 `json:"disc"`
	Position          *uint32                 `json:"position"`
	HasAccompaniment  *bool                   `json:"has_accompaniment"`
	AccompanimentCode *uint32                 `json:"accompaniment_code"`
}

// AlbumTracks 对齐 album_songs.rs:167-171。
type AlbumTracks struct {
	Page      domain.Page[AlbumTrack] `json:"page"`
	DiscCount *uint32                 `json:"disc_count"`
}
