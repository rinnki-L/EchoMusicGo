// Package videokit 提供视频端点共享的类型与解码辅助，逐字对齐上游
// crates/echo-api/src/util/video.rs 与 util/response.rs 的相关语义。
//
// 本包不注册 operation：video_detail / kmr_audio_mv / video_url /
// video_privilege / mv_collect* / user_video_collect 各自维护 Query/传输，
// 只复用这里的输出 DTO（Video / Source / Encoding / Resolutions / Artist /
// Tag / AudioFallbackFacts）与容错解码。
package videokit

import (
	"encoding/json"

	"probe/domain"
)

// Resolutions 对齐 util/video.rs:96-190（Deserialize + Serialize）。
// 五个清晰度档各带 hash/宽/高/字节数/码率；provider 扩展键进 Extension
// （对齐上游 #[serde(flatten)] extension）。
type Resolutions struct {
	LDHash     string  `json:"ld_hash"`
	LDWidth    *uint64 `json:"ld_width"`
	LDHeight   *uint64 `json:"ld_height"`
	LDFilesize *uint64 `json:"ld_filesize"`
	LDBitrate  *uint64 `json:"ld_bitrate"`

	SDHash     string  `json:"sd_hash"`
	SDWidth    *uint64 `json:"sd_width"`
	SDHeight   *uint64 `json:"sd_height"`
	SDFilesize *uint64 `json:"sd_filesize"`
	SDBitrate  *uint64 `json:"sd_bitrate"`

	HDHash     string  `json:"hd_hash"`
	HDWidth    *uint64 `json:"hd_width"`
	HDHeight   *uint64 `json:"hd_height"`
	HDFilesize *uint64 `json:"hd_filesize"`
	HDBitrate  *uint64 `json:"hd_bitrate"`

	FHDHash     string  `json:"fhd_hash"`
	FHDWidth    *uint64 `json:"fhd_width"`
	FHDHeight   *uint64 `json:"fhd_height"`
	FHDFilesize *uint64 `json:"fhd_filesize"`
	FHDBitrate  *uint64 `json:"fhd_bitrate"`

	QHDHash     string  `json:"qhd_hash"`
	QHDWidth    *uint64 `json:"qhd_width"`
	QHDHeight   *uint64 `json:"qhd_height"`
	QHDFilesize *uint64 `json:"qhd_filesize"`
	QHDBitrate  *uint64 `json:"qhd_bitrate"`

	// Extension 承接 #[serde(flatten)]，不单独序列化。
	Extension map[string]json.RawMessage `json:"-"`
}

// Source 对齐 util/video.rs:31-40。
type Source struct {
	Hash      string  `json:"hash"`
	Quality   string  `json:"quality"`
	Codec     string  `json:"codec"`
	Width     *uint64 `json:"width"`
	Height    *uint64 `json:"height"`
	SizeBytes *uint64 `json:"size_bytes"`
	BitRate   *uint64 `json:"bit_rate"`
}

// Encoding 对齐 util/video.rs:78-81。
type Encoding struct {
	Codec string      `json:"codec"`
	Facts Resolutions `json:"facts"`
}

// AudioFallbackFacts 对齐 util/video.rs:70-76。
type AudioFallbackFacts struct {
	PublishedCode *uint32 `json:"published_code"`
	UgcCode       *uint32 `json:"ugc_code"`
	ShortCode     *uint32 `json:"short_code"`
	OtherCode     *uint32 `json:"other_code"`
	StatusCode    *uint32 `json:"status_code"`
}

// Artist 对齐 util/video.rs:19-24。
type Artist struct {
	ID        *uint64                    `json:"id"`
	Name      string                     `json:"name"`
	AvatarURL string                     `json:"avatar_url"`
	Extension map[string]json.RawMessage `json:"extension"`
}

// Tag 对齐 util/video.rs:83-89。
type Tag struct {
	TagID     *uint64                    `json:"tag_id"`
	TagName   string                     `json:"tag_name"`
	Extension map[string]json.RawMessage `json:"extension"`
}

// Video 对齐 util/video.rs:43-67。
type Video struct {
	AudioFallbackFacts    *AudioFallbackFacts        `json:"audio_fallback_facts"`
	AudioFallbackEligible *bool                      `json:"audio_fallback_eligible"`
	ID                    *uint64                    `json:"id"`
	SongID                *uint64                    `json:"song_id"`
	Title                 string                     `json:"title"`
	Artist                string                     `json:"artist"`
	Artists               []Artist                   `json:"artists"`
	CoverURL              string                     `json:"cover_url"`
	Description           string                     `json:"description"`
	PublishedAt           string                     `json:"published_at"`
	DurationMS            *uint64                    `json:"duration_ms"`
	PlayCount             *uint64                    `json:"play_count"`
	CollectionCount       *uint64                    `json:"collection_count"`
	DownloadCount         *uint64                    `json:"download_count"`
	RecommendationCode    *uint32                    `json:"recommendation_code"`
	Sources               []Source                   `json:"sources"`
	Encodings             []Encoding                 `json:"encodings"`
	Tags                  []Tag                      `json:"tags"`
	Edition               string                     `json:"edition"`
	Extension             map[string]json.RawMessage `json:"extension"`
}

// Sources 对齐 util/video.rs:191-251：清晰度输出顺序为 fhd、hd、qhd、sd、ld
// （上游刻意先 fhd/hd 再 qhd，见 video.rs 的 push 顺序）；空 hash 跳过。
func (r Resolutions) Sources(codec string) []Source {
	out := make([]Source, 0, 5)
	if r.FHDHash != "" {
		out = append(out, Source{Hash: r.FHDHash, Quality: "fhd", Codec: codec, Width: r.FHDWidth, Height: r.FHDHeight, SizeBytes: r.FHDFilesize, BitRate: r.FHDBitrate})
	}
	if r.HDHash != "" {
		out = append(out, Source{Hash: r.HDHash, Quality: "hd", Codec: codec, Width: r.HDWidth, Height: r.HDHeight, SizeBytes: r.HDFilesize, BitRate: r.HDBitrate})
	}
	if r.QHDHash != "" {
		out = append(out, Source{Hash: r.QHDHash, Quality: "qhd", Codec: codec, Width: r.QHDWidth, Height: r.QHDHeight, SizeBytes: r.QHDFilesize, BitRate: r.QHDBitrate})
	}
	if r.SDHash != "" {
		out = append(out, Source{Hash: r.SDHash, Quality: "sd", Codec: codec, Width: r.SDWidth, Height: r.SDHeight, SizeBytes: r.SDFilesize, BitRate: r.SDBitrate})
	}
	if r.LDHash != "" {
		out = append(out, Source{Hash: r.LDHash, Quality: "ld", Codec: codec, Width: r.LDWidth, Height: r.LDHeight, SizeBytes: r.LDFilesize, BitRate: r.LDBitrate})
	}
	return out
}

// Author 对齐 util/video.rs:4-16（wire 形态，仅本包内用）。
type Author struct {
	AuthorID      *uint64                    `json:"author_id"`
	AuthorName    string                     `json:"author_name"`
	SizableAvatar string                     `json:"sizable_avatar"`
	Extension     map[string]json.RawMessage `json:"-"`
}

// WireTag 对齐 util/video.rs:83-89 的 wire 形态。
type WireTag struct {
	TagID   *uint64 `json:"tag_id"`
	TagName string  `json:"tag_name"`
}

// ArtistFrom 把单个 author 对象转成 Artist：avatar 走 domain.CoverURL（240）。
func ArtistFrom(a Author, source any) Artist {
	FillExtension(source, &a)
	return Artist{ID: a.AuthorID, Name: a.AuthorName, AvatarURL: domain.CoverURL(a.SizableAvatar), Extension: a.Extension}
}
