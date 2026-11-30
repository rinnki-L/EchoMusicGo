package artist_detail

// ArtistDetail 对齐 artist_detail.rs:35-47。
type ArtistDetail struct {
	ID          *uint64 `json:"id,omitempty"`
	Name        string  `json:"name"`
	AvatarURL   string  `json:"avatar_url"`
	Description string  `json:"description"`
	Birthday    string  `json:"birthday"`
	Fans        *uint64 `json:"fans,omitempty"`
	AlbumCount  *uint64 `json:"album_count,omitempty"`
	MVCount     *uint64 `json:"mv_count,omitempty"`
	Published   *bool   `json:"published,omitempty"`
}
