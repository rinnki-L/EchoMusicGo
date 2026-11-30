// Package playlistcard 承载推荐歌单类端点的共享 DTO（对齐 top_playlist.rs:66-93）。
package playlistcard

// PlaylistCard 推荐歌单卡片。
type PlaylistCard struct {
	ID        string           `json:"id"`
	Title     string           `json:"title"`
	Creator   string           `json:"creator"`
	CoverURL  string           `json:"cover_url"`
	SongCount *uint64          `json:"song_count,omitempty"`
	Metadata  PlaylistMetadata `json:"metadata"`
}

// PlaylistMetadata 歌单卡片元数据。
type PlaylistMetadata struct {
	PublicID          *uint64       `json:"public_id,omitempty"`
	AlternateGlobalID *string       `json:"alternate_global_id,omitempty"`
	CreatorID         *uint64       `json:"creator_id,omitempty"`
	CreatorAvatarURL  *string       `json:"creator_avatar_url,omitempty"`
	Description       *string       `json:"description,omitempty"`
	Tags              []PlaylistTag `json:"tags,omitempty"`
	PlayCount         *uint64       `json:"play_count,omitempty"`
	CollectionCount   *uint64       `json:"collection_count,omitempty"`
	PublishedAt       *string       `json:"published_at,omitempty"`
	SourceCode        *int64        `json:"source_code,omitempty"`
	KindCode          *uint32       `json:"kind_code,omitempty"`
	AlternateCoverURL *string       `json:"alternate_cover_url,omitempty"`
}

// PlaylistTag 歌单标签。
type PlaylistTag struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
