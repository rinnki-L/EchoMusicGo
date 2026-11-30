package artist_lists

// ArtistCard 对齐 artist_lists.rs:95-102。
type ArtistCard struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Creator  string   `json:"creator"`
	CoverURL string   `json:"cover_url"`
	Metadata Metadata `json:"metadata"`
}

// Metadata 对齐 artist_lists.rs:103-116。
type Metadata struct {
	AlbumCount      *uint64 `json:"album_count"`
	SongCount       *uint64 `json:"song_count"`
	FansCount       *uint64 `json:"fans_count"`
	MvCount         *uint64 `json:"mv_count"`
	Description     *string `json:"description"`
	Introduction    string  `json:"introduction"`
	SettledCode     *uint32 `json:"settled_code"`
	Heat            *uint64 `json:"heat"`
	HeatChange      *int64  `json:"heat_change"`
	SortChange      *int64  `json:"sort_change"`
	DynamicFrameURL string  `json:"dynamic_frame_url"`
}

// ArtistGroup 对齐 artist_lists.rs:117-121。
type ArtistGroup struct {
	Label   string       `json:"label"`
	Artists []ArtistCard `json:"artists"`
}

// Filter 对齐 artist_lists.rs:122-128。
type Filter struct {
	ID       string  `json:"id"`
	Label    string  `json:"label"`
	Category uint32  `json:"category"`
	Musician *uint32 `json:"musician"`
}

// Directory 对齐 artist_lists.rs:129-135。
type Directory struct {
	Groups      []ArtistGroup `json:"groups"`
	SexFilters  []Filter      `json:"sex_filters"`
	TypeFilters []Filter      `json:"type_filters"`
	Timestamp   *uint64       `json:"timestamp"`
}
