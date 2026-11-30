package playlist_detail

import "probe/domain"

// PlaylistDetail 对齐 playlist_detail.rs:61-89。
// creator_list_id 是只读身份，不是可变的云歌单 listid。
type PlaylistDetail struct {
	GlobalID         string            `json:"global_id"`
	PublicID         *uint64           `json:"public_id"`
	Title            string            `json:"title"`
	Description      string            `json:"description"`
	CoverURL         string            `json:"cover_url"`
	CreatorID        *uint64           `json:"creator_id"`
	CreatorListID    *uint64           `json:"creator_list_id"`
	CreatorName      string            `json:"creator_name"`
	CreatorAvatarURL string            `json:"creator_avatar_url"`
	SongCount        *uint64           `json:"song_count"`
	Revision         *uint64           `json:"revision"`
	PublishedAt      string            `json:"published_at"`
	CollectionCount  *uint64           `json:"collection_count"`
	Private          *bool             `json:"private"`
	PrivateCode      *uint32           `json:"private_code"`
	Published        *bool             `json:"published"`
	PublicationCode  *uint32           `json:"publication_code"`
	Tags             *string           `json:"tags"`
	CreatedAtSeconds *uint64           `json:"created_at_seconds"`
	UpdatedAtSeconds *uint64           `json:"updated_at_seconds"`
	CreatorGlobalID  *string           `json:"creator_global_id"`
	SourceCode       *uint32           `json:"source_code"`
	CustomCover      *bool             `json:"custom_cover"`
	CustomCoverCode  *uint32           `json:"custom_cover_code"`
	DefaultKind      *uint32           `json:"default_kind"`
	MusicTags        *[]domain.SongTag `json:"music_tags"`
}
