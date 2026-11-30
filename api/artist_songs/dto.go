package artist_songs

import "probe/domain"

// ArtistSong 对齐 artist_audios_new.rs:166-177（#[serde(flatten)] song）。
type ArtistSong struct {
	domain.SongSummary
	Metadata domain.CatalogSongFacts `json:"metadata"`
}
