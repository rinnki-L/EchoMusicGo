package top_album

// AlbumCard 对齐 top_album.rs:56-65。
type AlbumCard struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Creator     string   `json:"creator"`
	CoverURL    string   `json:"cover_url"`
	SongCount   *uint64  `json:"song_count"`
	PublishedAt string   `json:"published_at"`
	Metadata    Metadata `json:"metadata"`
}

// Metadata 对齐 top_album.rs:66-75。
type Metadata struct {
	ArtistID         *uint64 `json:"artist_id"`
	AdvertisementID  *uint64 `json:"advertisement_id"`
	Description      string  `json:"description"`
	FirstReleaseCode *uint32 `json:"first_release_code"`
	Privilege        *uint32 `json:"privilege"`
	QualityCode      *uint32 `json:"quality_code"`
	SpecialTag       string  `json:"special_tag"`
}

// Albums 对齐 top_album.rs:76-80。
type Albums struct {
	Regions   map[string][]AlbumCard `json:"regions"`
	Timestamp *uint64                `json:"timestamp"`
}
