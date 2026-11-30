package krm_audio

import "probe/domain"

// SongInformation 对齐 krm_audio.rs:70-83。
type SongInformation struct {
	PublishedAt      *string  `json:"published_at"`
	AlbumPublishedAt *string  `json:"album_published_at"`
	Language         *string  `json:"language"`
	Lyricist         *string  `json:"lyricist"`
	Composer         *string  `json:"composer"`
	BPM              *float64 `json:"bpm"`
	TempoCode        *string  `json:"tempo_code"`
	TempoDescription *string  `json:"tempo_description"`
}

// SongPresentation 对齐 krm_audio.rs:105-114。
type SongPresentation struct {
	ID          string                `json:"id"`
	Title       string                `json:"title"`
	AlbumID     string                `json:"album_id"`
	AlbumTitle  string                `json:"album_title"`
	CoverURL    string                `json:"cover_url"`
	Artists     []domain.ArtistDetail `json:"artists"`
	Information SongInformation       `json:"information"`
}
