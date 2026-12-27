package album_detail

import (
	"encoding/json"

	"probe/domain"
)

// AlbumDetail 对齐 album_detail.rs:46-60（端点独有 DTO）。
type AlbumDetail struct {
	ID          *uint64            `json:"id,omitempty"`
	Title       string             `json:"title"`
	Artists     []domain.ArtistRef `json:"artists"`
	CoverURL    string             `json:"cover_url"`
	PublishedAt string             `json:"published_at"`
	Publisher   string             `json:"publisher"`
	Description string             `json:"description"`
	Language    string             `json:"language"`
	Category    string             `json:"category"`
	Heat        *uint64            `json:"heat,omitempty"`
	Quality     *uint32            `json:"quality,omitempty"`
	Exclusive   *bool              `json:"exclusive,omitempty"`
	Published   *bool              `json:"published,omitempty"`

	// album_audios 联合响应新增的增强字段（album_detail 单端点不填，omitempty）。
	VideoURLs         []string        `json:"video_urls,omitempty"`
	DurationMS        *uint64         `json:"duration_ms,omitempty"`
	TagType           *uint64         `json:"tag_type,omitempty"`
	Tags              []string        `json:"tags,omitempty"`
	Style             json.RawMessage `json:"style,omitempty"`
	Summary           json.RawMessage `json:"summary,omitempty"`
	RatingCount       *uint64         `json:"rating_count,omitempty"`
	Rating            json.RawMessage `json:"rating,omitempty"`
	ProviderExtension json.RawMessage `json:"provider_extension,omitempty"`
}
