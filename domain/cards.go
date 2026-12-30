package domain

// 推荐歌单卡片与排行榜目录的共享 DTO。
//
// 二者都由 api 端点产出、被 services 与 ui 消费，属最低层的领域模型。放在
// domain（api 与 ui 的共同下游）而非 api 子包，可直接解耦 ui → api：ui 只需
// import domain 即可引用这些类型，不再直接依赖 api/playlistcard、api/rankcatalog。
//
// 出处：PlaylistCard 系列对齐 top_playlist.rs:66-93；Rank 对齐 util/rank_catalog.rs。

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

// Rank 对齐 rank_catalog.rs:26-35。
type Rank struct {
	ID              *uint64 `json:"id,omitempty"`
	Title           string  `json:"title"`
	CoverURL        string  `json:"cover_url"`
	Description     string  `json:"description"`
	UpdateFrequency string  `json:"update_frequency"`
	PublishedAt     *string `json:"published_at,omitempty"`
	Category        *uint32 `json:"category,omitempty"`
}
