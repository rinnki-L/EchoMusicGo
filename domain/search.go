// Package domain 是纯数据 DTO 层（对齐 EchoMusicNext crates/echo-api/src/domain.rs
// 与 domain/discovery.rs），不依赖任何上层包。JSON 标签对齐上游 serde 输出形态。
package domain

import (
	"encoding/json"

	"probe/domain/jsonutil"
)

// ArtistRef 对齐 domain.rs:20-24。
type ArtistRef struct {
	ID   *uint64 `json:"id"`
	Name string  `json:"name"`
}

// SongSummary 对齐 domain.rs:26-37。文本 id（album_id/id/hash）保留原始拼写。
type SongSummary struct {
	ID         string      `json:"id"`
	Hash       string      `json:"hash"`
	Title      string      `json:"title"`
	Artists    []ArtistRef `json:"artists"`
	AlbumID    string      `json:"album_id"`
	AlbumTitle *string     `json:"album_title"`
	DurationMS *uint64     `json:"duration_ms"`
	CoverURL   string      `json:"cover_url"`
	Privilege  *uint32     `json:"privilege"`
	// HasAccompaniment 是曲目是否提供伴奏版本（上游 SongMetadata /
	// playlistsong.Metadata 的 has_accompaniment，wire 常为 has_obbligato）。
	// 上游 SongSummary 本身没有此键；这里提升到摘要，供播放页/播放栏的
	// 「伴奏/原唱」切换与队列持久化使用。nil 表示未知，不显示切换。
	HasAccompaniment *bool `json:"has_accompaniment,omitempty"`
}

// Page 对齐 domain.rs:39-45。
type Page[T any] struct {
	Page     *uint32 `json:"page"`
	PageSize *uint32 `json:"page_size"`
	Total    *uint64 `json:"total"`
	Items    []T     `json:"items"`
}

// AlbumSummary 对齐 domain.rs:47-55。
type AlbumSummary struct {
	ID          *uint64     `json:"id"`
	Title       string      `json:"title"`
	Artists     []ArtistRef `json:"artists"`
	CoverURL    string      `json:"cover_url"`
	SongCount   *uint32     `json:"song_count"`
	PublishedAt string      `json:"published_at"`
}

// ArtistSummary 对齐 domain.rs:57-65。
type ArtistSummary struct {
	ID         *uint64 `json:"id"`
	Name       string  `json:"name"`
	AvatarURL  string  `json:"avatar_url"`
	AlbumCount *uint64 `json:"album_count"`
	SongCount  *uint64 `json:"song_count"`
	Fans       *uint64 `json:"fans"`
}

// PlaylistSummary 对齐 domain.rs:67-77。
type PlaylistSummary struct {
	ID          *uint64 `json:"id"`
	GlobalID    string  `json:"global_id"`
	Title       string  `json:"title"`
	CreatorID   string  `json:"creator_id"`
	CreatorName string  `json:"creator_name"`
	CoverURL    string  `json:"cover_url"`
	SongCount   *uint32 `json:"song_count"`
	PlayCount   *uint64 `json:"play_count"`
}

// LyricHit 对齐 domain.rs:79-85。
type LyricHit struct {
	Song     SongSummary      `json:"song"`
	Metadata CatalogSongFacts `json:"metadata"`
	LyricID  *uint64          `json:"lyric_id"`
	Excerpt  string           `json:"excerpt"`
}

// MvSummary 对齐 domain.rs:87-96。
type MvSummary struct {
	ID            *uint64     `json:"id"`
	Hash          string      `json:"hash"`
	Title         string      `json:"title"`
	Artists       []ArtistRef `json:"artists"`
	DurationMS    *uint64     `json:"duration_ms"`
	ThumbnailFile string      `json:"thumbnail_file"`
	CoverURL      string      `json:"cover_url"`
}

// Text / Range 对齐 domain/search.rs:1-14：搜索展示文本与 UTF-16 highlight 区间。
// offset 以 UTF-16 code unit 计（与 QString/QML 一致），UI 不做额外匹配。
type Text struct {
	Text       string  `json:"text"`
	Highlights []Range `json:"highlights"`
}

// Range 是 Text.Highlights 的一段 [start, start+length) UTF-16 区间。
type Range struct {
	Start  int `json:"start"`
	Length int `json:"length"`
}

// SongPresentation 对齐 domain/search.rs:15-24：歌曲搜索独有的展示事实，
// 与规范 SongSummary / 播放元数据分离。tag_details 用 json.RawMessage 侧载原样 JSON。
type SongPresentation struct {
	Title      Text            `json:"title"`
	Suffix     Text            `json:"suffix"`
	Auxiliary  Text            `json:"auxiliary"`
	Artists    []Text          `json:"artists"`
	Album      Text            `json:"album"`
	TagContent string          `json:"tag_content"`
	TagDetails json.RawMessage `json:"tag_details"`
}

// SearchSong 对齐 domain.rs:97-109：Go 用匿名嵌入表达 #[serde(flatten)]，
// SongSummary 的键在解码/序列化时平铺在同一层。
type SearchSong struct {
	// SearchPresentation 对齐 domain.rs:101：song-search 独有展示事实。
	SearchPresentation SongPresentation `json:"search_presentation"`
	// AudioID 是 Audioid，与 MixSongID（album_audio_id）不同。
	AudioID      *uint64          `json:"audio_id"`
	SongSummary                   // #[serde(flatten)]
	Metadata     CatalogSongFacts `json:"metadata"`
	Original     *bool            `json:"original"`
	OriginalCode *uint32          `json:"original_code"`
}

// SearchResults 对齐 domain.rs:115-124 的 tagged enum
// （serde(tag="kind", content="page", rename_all="snake_case")）。
type SearchResults struct {
	Kind  string // songs|albums|artists|playlists|lyrics|mvs
	Value any    // *Page[SearchSong] 等
}

// SearchResults Kind 取值（domain.rs:116-124 snake_case）。
const (
	ResultsSongs     = "songs"
	ResultsAlbums    = "albums"
	ResultsArtists   = "artists"
	ResultsPlaylists = "playlists"
	ResultsLyrics    = "lyrics"
	ResultsMvs       = "mvs"
)

// HotKeyword 对齐 domain.rs:126-134。
type HotKeyword struct {
	Keyword string  `json:"keyword"`
	Reason  string  `json:"reason"`
	Kind    *uint32 `json:"kind"`
	Icon    *uint32 `json:"icon"`
	JumpURL string  `json:"jump_url"`
	JSONURL string  `json:"json_url"`
}

// HotSearchGroup 对齐 domain.rs:136-140。
type HotSearchGroup struct {
	Title    string       `json:"title"`
	Keywords []HotKeyword `json:"keywords"`
}

// SearchKind 对齐 module/search.rs:12-21 的 snake_case 枚举。
type SearchKind int

const (
	KindSong SearchKind = iota
	KindAlbum
	KindAuthor
	KindSpecial
	KindLyric
	KindMv
	// KindAudiobook 复用 album 搜索端点（category=2）。追加在末尾，避免改变既有值。
	KindAudiobook
)

// SearchQuery 对齐 module/search.rs:22-29 的入参契约
// （校验规则由 api/search 线实现：keyword.Trim()!="" && page>=1 && 1<=page_size<=100）。
type SearchQuery struct {
	Keyword  string
	Kind     SearchKind
	Page     uint32
	PageSize uint32
}

// --- 解码纪律入口：所有 DTO 统一走 jsonutil.Decode（契约 §5） ---

func (x *ArtistRef) UnmarshalJSON(data []byte) error   { return jsonutil.Decode(data, x) }
func (x *SongSummary) UnmarshalJSON(data []byte) error { return jsonutil.Decode(data, x) }

// Page 的 wire 键是 pagesize（search.rs WirePage.pagesize），而 DTO 序列化键是
// page_size。解码时把 pagesize 归一成 page_size，两种拼写都接受。
func (x *Page[T]) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if v, ok := raw["pagesize"]; ok {
		if _, exists := raw["page_size"]; !exists {
			raw["page_size"] = v
		}
		delete(raw, "pagesize")
	}
	normalized, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	type plain Page[T]
	return jsonutil.Decode(normalized, (*plain)(x))
}
func (x *AlbumSummary) UnmarshalJSON(data []byte) error    { return jsonutil.Decode(data, x) }
func (x *ArtistSummary) UnmarshalJSON(data []byte) error   { return jsonutil.Decode(data, x) }
func (x *PlaylistSummary) UnmarshalJSON(data []byte) error { return jsonutil.Decode(data, x) }
func (x *LyricHit) UnmarshalJSON(data []byte) error        { return jsonutil.Decode(data, x) }
func (x *MvSummary) UnmarshalJSON(data []byte) error       { return jsonutil.Decode(data, x) }
func (x *SearchSong) UnmarshalJSON(data []byte) error      { return jsonutil.Decode(data, x) }
func (x *SearchResults) UnmarshalJSON(data []byte) error   { return jsonutil.Decode(data, x) }
func (x *HotKeyword) UnmarshalJSON(data []byte) error      { return jsonutil.Decode(data, x) }
func (x *HotSearchGroup) UnmarshalJSON(data []byte) error  { return jsonutil.Decode(data, x) }
