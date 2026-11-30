package kmr_audio_mv

// AudioFallbackFacts 对齐 util/video.rs:54-61。
type AudioFallbackFacts struct {
	PublishedCode *uint32 `json:"published_code"`
	UGCCode       *uint32 `json:"ugc_code"`
	ShortCode     *uint32 `json:"short_code"`
	OtherCode     *uint32 `json:"other_code"`
	StatusCode    *uint32 `json:"status_code"`
}

// Artist 对齐 util/video.rs:14-20。
type Artist struct {
	ID        *uint64        `json:"id"`
	Name      string         `json:"name"`
	AvatarURL string         `json:"avatar_url"`
	Extension map[string]any `json:"extension"`
}

// Source 对齐 util/video.rs:21-30。
type Source struct {
	Hash      string  `json:"hash"`
	Quality   string  `json:"quality"`
	Codec     string  `json:"codec"`
	Width     *uint64 `json:"width"`
	Height    *uint64 `json:"height"`
	SizeBytes *uint64 `json:"size_bytes"`
	BitRate   *uint64 `json:"bit_rate"`
}

// Encoding 对齐 util/video.rs:62-66。
type Encoding struct {
	Codec string         `json:"codec"`
	Facts map[string]any `json:"facts"`
}

// Tag 对齐 util/video.rs:67-75。
type Tag struct {
	TagID     *uint64        `json:"tag_id"`
	TagName   string         `json:"tag_name"`
	Extension map[string]any `json:"extension"`
}

// Video 对齐 util/video.rs:31-53。
type Video struct {
	AudioFallbackFacts    *AudioFallbackFacts `json:"audio_fallback_facts"`
	AudioFallbackEligible *bool               `json:"audio_fallback_eligible"`
	ID                    *uint64             `json:"id"`
	SongID                *uint64             `json:"song_id"`
	Title                 string              `json:"title"`
	Artist                string              `json:"artist"`
	Artists               []Artist            `json:"artists"`
	CoverURL              string              `json:"cover_url"`
	Description           string              `json:"description"`
	PublishedAt           string              `json:"published_at"`
	DurationMS            *uint64             `json:"duration_ms"`
	PlayCount             *uint64             `json:"play_count"`
	CollectionCount       *uint64             `json:"collection_count"`
	DownloadCount         *uint64             `json:"download_count"`
	RecommendationCode    *uint32             `json:"recommendation_code"`
	Sources               []Source            `json:"sources"`
	Encodings             []Encoding          `json:"encodings"`
	Tags                  []Tag               `json:"tags"`
	Edition               string              `json:"edition"`
	Extension             map[string]any      `json:"extension"`
}
