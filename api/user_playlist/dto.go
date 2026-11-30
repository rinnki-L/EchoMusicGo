package user_playlist

import "probe/domain"

// CloudPlaylistKind 对齐 user_playlist.rs:79-85 的 CloudPlaylistKind。
type CloudPlaylistKind string

const (
	KindOwned     CloudPlaylistKind = "owned"
	KindCollected CloudPlaylistKind = "collected"
	KindUnknown   CloudPlaylistKind = "unknown"
)

// UserPlaylist 对齐 user_playlist.rs:86-126。
type UserPlaylist struct {
	CloudListID        *uint64           `json:"cloud_list_id"`
	GlobalID           string            `json:"global_id"`
	CreatorGlobalID    string            `json:"creator_global_id"`
	Title              string            `json:"title"`
	DescriptionPresent bool              `json:"description_present"`
	TagsPresent        bool              `json:"tags_present"`
	Description        string            `json:"description"`
	Tags               string            `json:"tags"`
	CoverURL           string            `json:"cover_url"`
	CreatorID          *uint64           `json:"creator_id"`
	CreatorName        string            `json:"creator_name"`
	CreatorListID      *uint64           `json:"creator_list_id"`
	SongCount          *uint64           `json:"song_count"`
	Revision           *uint64           `json:"revision"`
	SortIndex          *int64            `json:"sort_index"`
	SourceCode         *uint32           `json:"source_code"`
	Kind               CloudPlaylistKind `json:"kind"`
	KindCode           *uint32           `json:"kind_code"`
	Editable           *bool             `json:"editable"`
	Private            *bool             `json:"private"`
	Published          *bool             `json:"published"`
	Deleted            *bool             `json:"deleted"`
	Dropped            *bool             `json:"dropped"`
	CustomCover        *bool             `json:"custom_cover"`
	DefaultKind        *uint32           `json:"default_kind"`
	FlagCodes          PlaylistFlagCodes `json:"flag_codes"`
	CreatedAtSeconds   *uint64           `json:"created_at_seconds"`
	UpdatedAtSeconds   *uint64           `json:"updated_at_seconds"`
}

// PlaylistFlagCodes 对齐 user_playlist.rs:118-126：独立保留原始码值。
type PlaylistFlagCodes struct {
	Editable    *uint32 `json:"editable"`
	Private     *uint32 `json:"private"`
	Published   *uint32 `json:"published"`
	Deleted     *uint32 `json:"deleted"`
	Dropped     *uint32 `json:"dropped"`
	CustomCover *uint32 `json:"custom_cover"`
}

// UserPlaylists 对齐 user_playlist.rs:127-134。
type UserPlaylists struct {
	Page            domain.Page[UserPlaylist] `json:"page"`
	UserID          *uint64                   `json:"user_id"`
	TotalRevision   *uint64                   `json:"total_revision"`
	CollectionCount *uint64                   `json:"collection_count"`
	AlbumCount      *uint64                   `json:"album_count"`
}
